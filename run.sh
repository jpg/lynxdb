# Usage: run.sh FOLDER ROUNDS. The versions take turns, and each starts equally often
# when ROUNDS is a multiple of 3. "control" is today's LynxDB a second time.
S=$1; O=$S/rounds; mkdir -p $O; rm -f $O/round-*.txt
V=(today control goaring); T=(lynx lynx lynx-goaring)
for ((r=1; r<=$2; r++)); do for ((k=0; k<3; k++)); do i=$(( (k+r-1)%3 )); c=${T[$i]}
 { echo "# ${V[$i]}"
 (cd $S/$c/pkg/lake/catalog && $S/bin/$c.catalog -test.run '^$' -test.bench 'DeletionVector|CachedDeletes' -test.benchtime 100ms)
 (cd $S/$c/pkg/lake/parquetscan && $S/bin/$c.parquetscan -test.run '^$' -test.bench '^BenchmarkDeletes$/.*/^(0|5|30)pct$' -test.benchtime 100ms)
 (cd $S/$c/pkg/lake/exec && $S/bin/$c.exec -test.run '^$' -test.bench '^BenchmarkDeletes$/.*/^(0|5|30)pct$' -test.benchtime 100ms)
 } >> $O/round-$(printf %02d $r).txt 2>&1; done; done
