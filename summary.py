import re,glob,sys,statistics as st,collections
d=collections.defaultdict(lambda:collections.defaultdict(list)); order=[]
for f in sorted(glob.glob(sys.argv[1]+'/round-*.txt')):
    c=p=None
    for l in open(f):
        if l.startswith('# '): c=l[2:].strip()
        elif l.startswith('pkg:'): p=l.split('/')[-1].strip()
        elif re.match(r'Benchmark\S+\s+\d',l):
            t=l.split(); k=p+' '+re.sub(r'-\d+$','',t[0].replace('Benchmark',''))
            if k not in order: order.append(k)
            d[k][c].append(float(t[2])/1000)
        elif re.search('FAIL|panic',l): print(f,l)
V=('today','control','goaring')
print('Medians in us, then each version against today in the same round: median ratio (lowest-highest), below 1 is faster')
print('%-44s'%''+''.join('%10s'%v for v in V)+''.join('%24s'%v for v in V[1:]))
for k in order:
    x=d[k]; n={len(x[v]) for v in V}; assert len(n)==1,(k,n)
    s='%-44s'%k+''.join('%10.1f'%st.median(x[v]) for v in V)
    for v in V[1:]:
        r=[a/b for a,b in zip(x[v],x['today'])]; s+='%24s'%('%.3f (%.3f-%.3f)'%(st.median(r),min(r),max(r)))
    print(s)
print('rounds:',n)
if '-v' in sys.argv:
    for k in order:
        print(k)
        for v in V[1:]: print('  %-9s'%v+' '.join('%.3f'%(a/b) for a,b in zip(d[k][v],d[k]['today'])))
