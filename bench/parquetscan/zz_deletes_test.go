package parquetscan_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"testing"
	"time"

	"github.com/lynxbase/parquet-go"

	"github.com/lynxbase/lynxdb/pkg/colstore/exec"
	"github.com/lynxbase/lynxdb/pkg/colstore/exec/irplan"
	"github.com/lynxbase/lynxdb/pkg/lake/catalog"
	"github.com/lynxbase/lynxdb/pkg/lake/parquetscan"
	"github.com/lynxbase/lynxdb/pkg/objstore"
	"github.com/lynxbase/lynxdb/pkg/query"
)

// BenchmarkDeletes runs whole queries over an Iceberg file of 1,000,000 rows
// in 8 row groups, held in memory, with a deletion vector.
func BenchmarkDeletes(b *testing.B) {
	const rows, group = 1_000_000, 125_000
	type row struct {
		ID      int64  `parquet:"id"`
		Service string `parquet:"service"`
		Status  int32  `parquet:"status"`
	}
	schema := parquet.NewSchema("root", parquet.Group{
		"id":      parquet.FieldID(parquet.Int(64), 1),
		"service": parquet.FieldID(parquet.Encoded(parquet.String(), &parquet.RLEDictionary), 2),
		"status":  parquet.FieldID(parquet.Int(32), 3),
	})
	var buf bytes.Buffer
	w := parquet.NewGenericWriter[row](&buf, schema, parquet.MaxRowsPerRowGroup(group))
	for g := 0; g < rows; g += group {
		part := make([]row, group)
		for i := range part {
			n := g + i
			part[i] = row{int64(n), fmt.Sprintf("service-%02d", n*7%64), 200}
			if n%10 == 0 {
				part[i].Status = 500
			}
		}
		if _, err := w.Write(part); err != nil {
			b.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		b.Fatal(err)
	}
	store := objstore.NewMemStore()
	ctx := context.Background()
	put := func(key string, data []byte) {
		if _, err := store.Put(ctx, key, bytes.NewReader(data), objstore.PutOptions{ContentLength: int64(len(data))}); err != nil {
			b.Fatal(err)
		}
	}
	put("tbl/data/d.parquet", buf.Bytes())
	meta, _ := json.Marshal(map[string]any{
		"format-version": 3, "table-uuid": "u", "location": "s3://lake/tbl",
		"current-schema-id": 0, "current-snapshot-id": 10,
		"schemas": []map[string]any{{"schema-id": 0, "type": "struct", "fields": []map[string]any{
			{"id": 1, "name": "id", "required": true, "type": "long"},
			{"id": 2, "name": "service", "required": true, "type": "string"},
			{"id": 3, "name": "status", "required": true, "type": "int"},
		}}},
		"snapshots": []map[string]any{{"snapshot-id": 10, "sequence-number": 3, "schema-id": 0, "manifest-list": "s3://lake/tbl/metadata/s.avro"}},
	})
	snap, err := catalog.ParseTableMetadata(meta, "s3://lake/tbl/metadata/v1.metadata.json", 10)
	if err != nil {
		b.Fatal(err)
	}
	queries := []struct{ name, text string }{
		{"count", `source=t | stats count() as n`},
		{"filter-group", `source=t | where status = 500 | stats count() as n by service`},
		{"sum", `source=t | stats sum(id) as n by service`},
	}
	for _, pct := range []int{0, 1, 5, 30} {
		r := rand.New(rand.NewSource(int64(pct)))
		var del []uint64
		for i := uint64(0); i < rows; i++ {
			if r.Intn(100) < pct {
				del = append(del, i)
			}
		}
		task := catalog.FileScanTask{DataFilePath: "s3://lake/tbl/data/d.parquet", FileSizeBytes: int64(buf.Len()), RecordCount: rows, SequenceNumber: 1}
		if pct > 0 {
			raw, offs, err := catalog.EncodePuffinDeletionVectors([]catalog.PuffinDeletionVectorEntry{
				{ReferencedDataFile: task.DataFilePath, SnapshotID: 10, SequenceNumber: 3, Bitmap: benchDV(del)}})
			if err != nil {
				b.Fatal(err)
			}
			key := fmt.Sprintf("tbl/data/dv%d.puffin", pct)
			put(key, raw)
			task.DeletionVector = &catalog.DeletionVectorRef{FilePath: "s3://lake/" + key, FileSizeBytes: int64(len(raw)),
				ContentOffset: offs[0][0], ContentSizeInBytes: offs[0][1], Cardinality: int64(len(del)), SequenceNumber: 3, ReferencedDataFile: task.DataFilePath}
		}
		mc, ic := parquetscan.NewMetadataCache(64<<20), catalog.NewMetadataCache(64<<20, nil, nil)
		for _, q := range queries {
			comp, err := query.Compile(q.text)
			if err != nil {
				b.Fatal(err)
			}
			plan, err := irplan.Plan(comp.Plan, irplan.Options{Now: time.Now(), Ctx: ctx})
			if err != nil {
				b.Fatal(err)
			}
			b.Run(fmt.Sprintf("%s/%dpct", q.name, pct), func(b *testing.B) {
				for b.Loop() {
					src, err := parquetscan.OpenIceberg(ctx, []catalog.FileScanTask{task}, snap, parquetscan.IcebergSourceOptions{Store: store, Bucket: "lake", MetaCache: mc, IcebergCache: ic})
					if err != nil {
						b.Fatal(err)
					}
					res, err := exec.RunExternal(ctx, src, plan, exec.Options{Workers: 4})
					if err != nil {
						b.Fatal(err)
					}
					if q.name == "count" && res.Value(0, 0).Int != int64(rows-len(del)) {
						b.Fatal("wrong count", res.Value(0, 0).Int)
					}
					src.Close()
				}
			})
		}
	}
}
