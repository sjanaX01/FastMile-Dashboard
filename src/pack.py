"""Offline build for Windows, Linux and macOS. Run via the top-level runner."""
from pathlib import Path
import io,os,sys,tarfile,hashlib,base64,gzip,re,subprocess,shutil,tempfile
root=Path(__file__).resolve().parent
if not __debug__ or sys.version_info < (3,11):
 raise SystemExit("Use Python 3.11 or newer with assertions enabled.")
out=root.parent/"dist"
out.mkdir(exist_ok=True)
scratch=tempfile.TemporaryDirectory(dir=root.parent,prefix=".compile-")
build=Path(scratch.name)
os.environ.update(CGO_ENABLED="0",GOENV="off",GOTOOLCHAIN="local",GOPROXY="off",GOWORK="off",GOFLAGS="")
def sha(b):return hashlib.sha256(b).hexdigest()
def source_list():
 rows=[]
 for path in sorted(root.rglob('*')):
  if path.is_symlink():raise SystemExit("Do not use symlinks under src")
  if not path.is_file() or path.name in ('.DS_Store','Thumbs.db'):continue
  name=path.relative_to(root.parent).as_posix()
  if any(c in name for c in '\n\r\\'):raise SystemExit('Unsupported file name in src')
  rows.append(sha(path.read_bytes())+'  '+name+'\n')
 return ''.join(rows)
original=source_list()
def read(p):return (root/p).read_bytes().replace(b'\r\n',b'\n')
def run(*cmd,cwd=root,**env):
 result=subprocess.run(cmd,cwd=cwd,env={**os.environ,**env},stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
 if result.returncode:
  sys.stderr.buffer.write(result.stdout)
  raise SystemExit("    [ERROR]  Build stopped. Check the details above.")
vendor=read('vendor/fullspeed.sh')
assert sha(vendor)=="f1723c0bb0d7679dfb341bac8941a1d3b046b5fd487a4237ecfb05ec3a38f1d8"
assert sha(read('vendor/ipa.sh'))=="77a95f4571e7d43071e571355dfda7d2e8907480cb1eb13d1e4646da7512ca37"
assert sha(read('vendor/aod311nk.sh'))=="e0757e1f974b132023078951ff9ba47a793c9be7abcff0715c4d6e427f16a0c3"
shell_cmd=['/bin/sh']
if os.name=='nt':
 git_shell=Path(os.environ.get("ProgramFiles",r"C:\Program Files"))/"Git"/"bin"/"bash.exe"
 if not git_shell.exists():
  git=shutil.which("git")
  if git:git_shell=Path(git).parent.parent/"bin"/"bash.exe"
 if not git_shell.exists(): raise SystemExit("Install Git for Windows for the shell checks.")
 shell_cmd=[str(git_shell),'--noprofile','--norc']
def shell(*args,cwd=root):
 run(*shell_cmd,*args,cwd=cwd)
print('    01/03   Dashboard tests and ARMv7 build',flush=True)
run('go','test','./...',cwd=root/'portal')
for f in (root/'portal/web').glob('*.js'):run('node','--check',str(f))
run('go','build','-buildvcs=false','-trimpath','-ldflags','-s -w','-o',str(build/'portal'),'.',cwd=root/'portal',GOOS="linux",GOARCH="arm",GOARM="7")
portal=(build/'portal').read_bytes()
assert portal[:5]==b'\x7fELF\x01' and portal[18:20]==b'\x28\x00'
helpers=read('vendor/aod311nk.sh').decode().replace("\r\n","\n")
def function(name):
 return re.search('^'+name+r'\(\) \{.*?^\}',helpers,re.M|re.S).group()
setup=read('setup.sh').decode().replace('@@ACCESS_HELPERS@@',function("safe_file")+'\n'+function("cfgget"))
for n in ('265','268','281','OFFLOAD'):
 value=re.search('^SUM_'+n+'=([a-f0-9]{64})$',vendor.decode(),re.M)[1]
 if n!="OFFLOAD":assert value in read('vendor/ipa.sh').decode()
 setup=setup.replace('@@'+('ENGINE' if n=='OFFLOAD' else n)+'@@',value)
assert '@@' not in setup
(build/'setup.sh').write_bytes(setup.encode())
files={'setup.sh':setup.encode(),'portal':portal,'fullspeed.sh':vendor}
for key in ['fastmile','admin.sh','ui.sh','banner.txt','portal/boot.sh','portal/register.sh','portal/remove.sh','vendor/LICENSE-GPL2','vendor/LICENSE-DC']:
 files[Path(key).name]=read(key)
files['manifest']=''.join(sha(v)+'  '+k+'\n' for k,v in files.items()).encode()
buf=io.BytesIO()
with tarfile.open(fileobj=buf,mode='w',format=tarfile.USTAR_FORMAT) as tf:
 for k,v in files.items():
  info=tarfile.TarInfo(k);info.mode=0o600;info.size=len(v);tf.addfile(info,io.BytesIO(v))
data=gzip.compress(buf.getvalue(),compresslevel=8,mtime=0)
art=read('banner.txt').decode().rstrip()
if 'ONE_ART' in art.splitlines():raise SystemExit('The banner cannot contain a standalone ONE_ART delimiter.')
head=read('entry.sh').decode().replace('@@UI@@',read('ui.sh').decode()).replace('@@HASH@@',sha(data)).replace('@@ART@@',art).rstrip()+'\n'
head=head.replace('@@START@@',str(head.count('\n')+1))
(build/'header.sh').write_bytes(head.encode())
package=head.encode()+base64.encodebytes(data)
assert gzip.decompress(base64.b64decode(package[len(head.encode()):]))==buf.getvalue()
assert b'\r' not in package
(build/'fastmile-one.sh').write_bytes(package)
print('    02/03   Shell checks, login summaries and archive',flush=True)
for name,body in files.items():
 if name.endswith('.sh') or name=='fastmile': (build/name).write_bytes(body)
(build/'test-admin.sh').write_bytes(read('test-admin.sh'))
shell('-c','set -e; for f in header.sh setup.sh admin.sh ui.sh fastmile boot.sh register.sh remove.sh fullspeed.sh test-admin.sh; do /bin/sh -n "$f"; done; /bin/sh test-admin.sh',cwd=build)
shell('-c','/bin/sh test-ui.sh')
with tarfile.open(fileobj=io.BytesIO(data),mode='r:gz') as bundled:
 for name,body in files.items():assert bundled.extractfile(name).read()==body
if sys.platform!='darwin':
 shell('-c','/bin/sh fastmile-one.sh verify',cwd=build)
loader=build/'windows';loader.mkdir(exist_ok=True)
for width in (80,48):
 preview=subprocess.check_output([*shell_cmd,'-c','/bin/sh preview.sh'],cwd=root,
     env={**os.environ,'NO_COLOR':'','FM_WIDTH':str(width),'FM_COLOR':'1'})
 assert b'END OF PREVIEW' in preview and b'\x1b[' in preview and b'<sample only>' in preview
 (loader/f'preview{width}.txt').write_bytes(preview)
(loader/'fastmile-one.sh').write_bytes(package)
shutil.copyfile(root/'launcher/main.go',loader/'main.go')
print('    03/03   Windows launcher and preview',flush=True)
run('go','build','-buildvcs=false','-trimpath','-ldflags','-s -w','-o',str(build/'FastMile-One.exe'),'main.go',cwd=loader,GOOS='windows',GOARCH='amd64')
assert package in (build/'FastMile-One.exe').read_bytes()
if original!=source_list():raise SystemExit("Files changed during build. Run again.")
outputs=['fastmile-one.sh','FastMile-One.exe']
checks=original+''.join(sha((build/name).read_bytes())+'  dist/'+name+'\n' for name in outputs)
(build/'files.sha256').write_bytes(checks.encode('utf-8'))
for name in outputs+['files.sha256']:
 (build/name).replace(out/name)
scratch.cleanup()
