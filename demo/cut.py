import json,sys,subprocess,os
out,dst=sys.argv[1:3]; m=json.load(open(out+"/marks.json")); b=m["began"]; f=[(n,t-b) for n,t in m["frames"]]; end=m["marks"][-1][1]
keep=[];p=0
for a,c in m["cuts"]: keep.append((p,a)); p=c
keep.append((p,end)); lines=[];total=0
for a,c in keep:
    for i,(n,t) in enumerate(f):
        e=f[i+1][1] if i+1<len(f) else end
        s,e=max(t,a),min(e,c)
        if e>s: lines.append(f"file '{out}/frames/{n}'\nduration {e-s:.4f}"); total+=e-s; last=n
open(out+"/list","w").write("\n".join(lines)+f"\nfile '{out}/frames/{last}'\n")
print("seconds",round(total,1),"frames",len(f)); print([(n,round(t-sum(min(c,t)-a for a,c in m["cuts"] if a<t),1)) for n,t in m["marks"]])
subprocess.run(["ffmpeg","-loglevel","error","-y","-f","concat","-safe","0","-i",out+"/list","-vf","fps=30,scale=1920:1080:flags=lanczos,format=yuv420p","-c:v","libx264","-preset","slow","-crf","19","-movflags","+faststart","-t",str(total),dst],check=True)
