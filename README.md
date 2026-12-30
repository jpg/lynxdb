# Timings: LynxDB with Goaring

This branch holds the results and the benchmark programs for the
[`goaring` branch](https://github.com/jpg/lynxdb/tree/goaring), an unofficial,
modified copy of [LynxDB](https://github.com/lynxbase/lynxdb) that uses
[Goaring](https://github.com/jpg/goaring) 1.0.0 in place of
RoaringBitmap/roaring 2.36.0.
[See the changes](https://github.com/jpg/lynxdb/compare/main...goaring).
It is based on LynxDB 69b855d, of 29 December 2026.

## In short

LynxDB uses roaring bitmaps for the deleted rows of Iceberg tables, so that is
where the differences are.

- With deleted rows, 11 of the 12 queries we timed take 4 to 40% less time, and
  the other is level.
- With no deleted rows, nothing changes.

## Results

Apple M1 Max, Go 1.27.4, `GOEXPERIMENT=simd`. Medians of 9 rounds, with the
versions taking turns. The change column compares the two round by round. LynxDB
timed against itself differed by up to 2%, so read anything that small as no
change.

| Whole queries | LynxDB | With Goaring | Change |
|---|--:|--:|--:|
| **Iceberg file of 1M rows, 5% deleted** | | | |
| Count | 391 µs | 330 µs | −16% |
| Filter, then count by service | 3.50 ms | 3.36 ms | −4% |
| Sum by service | 4.77 ms | 4.65 ms | −2% |
| **The same, 30% deleted** | | | |
| Count | 827 µs | 524 µs | −37% |
| Filter, then count by service | 3.62 ms | 3.29 ms | −9% |
| Sum by service | 4.49 ms | 4.24 ms | −7% |
| **8 files of 50,000 rows with LynxDB's index, 5% deleted** | | | |
| Count | 325 µs | 289 µs | −12% |
| Count the rows with a word | 10.82 ms | 9.51 ms | −12% |
| Count by severity | 6.71 ms | 4.99 ms | −26% |
| **The same, 30% deleted** | | | |
| Count | 482 µs | 291 µs | −40% |
| Count the rows with a word | 9.40 ms | 8.88 ms | −5% |
| Count by severity | 4.82 ms | 4.33 ms | −10% |

| Smaller steps | LynxDB | With Goaring | Change |
|---|--:|--:|--:|
| Decode a deletion vector, 50,000 rows | 26.4 µs | 24.6 µs | −7% |
| Load a cached set of 50,000 deleted rows | 16.9 µs | 0.3 µs | −98% |
| Memory allocated by that load | 105 KB | 256 B | |

Of the 427 benchmarks in LynxDB, 3 use these bitmaps: the decoding above, and two
that load a very small set, which do not change.

## What the branch does

The gains come from the library and from how the branch uses it:

- Row groups read their deleted rows in batches, with `Cursor.Fill`
  (`pkg/lake/parquetscan/late_mat.go`).
- The deleted rows in a block are counted with `Rank`
  (`pkg/lake/exec/tier0.go`).
- Indexed queries skip a block's deleted rows in order, with a `Cursor`, instead
  of looking up every row (`pkg/lake/exec/tier1.go`).
- Cached sets are shared between queries instead of cloned
  (`pkg/lake/catalog/deletes.go`). That is the 0.3 µs above.

LynxDB's tests in `pkg/lake/...` and `pkg/api/rest` pass.

## To run it again

In a working folder, with `GOEXPERIMENT=simd`:

1. Make two copies of LynxDB: `lynx` (69b855d) and `lynx-goaring` (this fork's
   `goaring` branch, 5ea0110).
2. Copy the folders in `bench` into `pkg/lake` of each. Of the files that end in
   `.goaring` or `.roaringbitmap`, keep the one for that copy's library, and
   remove that ending.
3. In each copy, for `catalog`, `parquetscan` and `exec`:
   `go test -c -o FOLDER/bin/COPY.PACKAGE ./pkg/lake/PACKAGE`.
4. `bash run.sh FOLDER 9`, then `python3 summary.py FOLDER/rounds -v`.

Every round is in [`rounds`](rounds), and the medians with their spread are in
[`summary.txt`](summary.txt).

LynxDB is a trademark of Evgenii Orlov. This work is not connected with or
endorsed by the LynxDB project. Apache License 2.0, like LynxDB.
