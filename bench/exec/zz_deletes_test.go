package lakeexec_test

import (
	"context"
	"fmt"
	"math/rand"
	"testing"

	"github.com/lynxbase/lynxdb/pkg/lake/catalog"
)

type deletedCatalog struct{ files []catalog.LakeFile }

func (c deletedCatalog) ListFiles(context.Context, string, int64) ([]catalog.LakeFile, error) {
	return c.files, nil
}

// BenchmarkDeletes runs whole queries over 8 indexed files of 50,000 rows.
func BenchmarkDeletes(b *testing.B) {
	const files, rows = 8, 50_000
	fix := setupLakeBenchFixture(b, files, rows)
	plain, err := fix.cat.ListFiles(context.Background(), "s3://bench-lake/otel/", 0)
	if err != nil || len(plain) != files {
		b.Fatal(len(plain), err)
	}
	for _, pct := range []int{0, 1, 5, 30} {
		list := append([]catalog.LakeFile(nil), plain...)
		r := rand.New(rand.NewSource(int64(pct)))
		for f := range list {
			var del []uint64
			for i := uint64(0); i < rows; i++ {
				if r.Intn(100) < pct {
					del = append(del, i)
				}
			}
			if pct > 0 {
				list[f].PositionalDeletes = benchDV(del)
			}
		}
		fix.cat = deletedCatalog{list}
		for _, q := range []struct{ name, text string }{
			{"count", "stats count()"},
			{"word", "where match(body, 'timeout') | stats count()"},
			{"severity", "stats count() by severity_text"},
		} {
			b.Run(fmt.Sprintf("%s/%dpct", q.name, pct), func(b *testing.B) { runLakeBenchQuery(b, fix, q.text, false) })
		}
	}
}
