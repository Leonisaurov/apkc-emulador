from pathlib import Path
import gzip,stat,sys,shutil,os
root,out=map(Path,sys.argv[1:])
def pad(balance):
 return b'\0'*((-balance)%4)
def emit(f,ino,path,mode,size,data):
 name=str(path).encode()+b'\x00'
 fields=[ino,mode,0,0,2 if stat.S_ISDIR(mode) else 1,0,size,0,0,0,0,len(name),0]
 header=b'070701'+''.join('%08x'%i for i in fields).encode()
 f.write(header+name+pad(len(header)+len(name)))
 if hasattr(data,'read'):shutil.copyfileobj(data,f,length=1<<20)
 else:f.write(data)
 f.write(pad(size))
with out.open('wb') as raw, gzip.GzipFile(filename='',fileobj=raw,mode='wb',compresslevel=1,mtime=0) as f:
 for i,p in enumerate(sorted(root.rglob('*')),1):
  name=p.relative_to(root)
  st=p.lstat()
  if stat.S_ISDIR(st.st_mode): emit(f,i,name,st.st_mode,0,b'')
  elif stat.S_ISLNK(st.st_mode):
   data=os.readlink(p).encode();emit(f,i,name,st.st_mode,len(data),data)
  elif stat.S_ISREG(st.st_mode):
   with p.open('rb') as data:emit(f,i,name,st.st_mode,st.st_size,data)
  else:raise ValueError(str(p))
 emit(f,0,'TRAILER!!!',0,0,b'')
