"""Rebuild the offline kits from pinned upstream archives. Python 3.8+."""
from pathlib import Path
import argparse,io,hashlib,tarfile,subprocess,zipfile
ROOT=Path(__file__).resolve().parent
DIST=ROOT/'dist'
SET=ROOT/'setup'
DIST.mkdir(exist_ok=True)
pins={
 'cacert-2026-12-03.pem':(None,None,'e356a5219f234da64b8589947e3a6f1ed9fc0906358c8d354d804bf3c0ff2f12'),
 'ttyd.aarch64':('tsl0922/ttyd','1.7.7','b38acadd89d1d396a0f5649aa52c539edbad07f4bc7348b27b4f4b7219dd4165'),
 'frp_0.72.1_linux_arm64.tar.gz':('fatedier/frp','v0.72.1','3e871c34999cc25a20078fe3ccd3e58c6bdd339abe7a07320c5431cb08f0ce2d'),
 'caddy_2.11.9_linux_arm64.tar.gz':('caddyserver/caddy','v2.11.9','5e377cff994fc9362a6fcf695c53f226cfca3a3ef85bd3a3687cf252d6310165')}
def sha(data):return hashlib.sha256(data).hexdigest()
def dep(name,member=None):
 repo,tag,h=pins[name]
 src=DIST/'cache'/name
 for d in ['cache','parts','downloads']:
  f=DIST/d/name
  if f.exists() and sha(f.read_bytes())==h:src=f;break
 else:
  if not args.download:raise SystemExit('Missing or invalid '+name+' (use --download)')
  src.parent.mkdir(exist_ok=True)
  url=f'https://github.com/{repo}/releases/download/{tag}/{name}' if repo else f'https://curl.se/ca/{name}'
  subprocess.run(['curl','-fL','--retry','3','-o',str(src),url],check=True)
 if sha(src.read_bytes())!=h:raise ValueError('Checksum failed '+name)
 if not member:return src.read_bytes()
 with tarfile.open(src) as tar:
  info=next(x for x in tar if x.isfile() and Path(x.name).name==member)
  return tar.extractfile(info).read()
def pack(name,files):
 data={path:(SET/path).read_bytes() for path in files}
 data['cacert.pem']=dep('cacert-2026-12-03.pem')
 data.update(binaries)
 for key,b in binaries.items():
  if b[:6]!=b'\x7fELF\x02\x01' or b[18:20]!=b'\xb7\x00':raise ValueError('Wrong architecture '+key)
 data['SHA256SUMS']=''.join(f'{sha(b)}  {n}\n' for n,b in data.items()).encode()
 out=DIST/(name+'.tar.gz')
 with tarfile.open(out,'w:gz',compresslevel=4) as z:
  for k,b in data.items():
   i=tarfile.TarInfo(k);i.size=len(b);i.mode=0o755 if k in binaries or k.endswith('.sh') else 0o644
   z.addfile(i,io.BytesIO(b))
 with tarfile.open(out) as z:
  for n,b in data.items():
   if z.extractfile(n).read()!=b:raise ValueError(n)
 print(out.name,out.stat().st_size,sha(out.read_bytes()))
 # Export only the validated board archive and an explicit, credential-free file list.
 guide=(ROOT.parent/'docs/07-panel.md').read_text(encoding='utf-8')
 for link in ('03-network.md','05-portal.md'):
  guide=guide.replace('('+link+')','(https://github.com/kzeng/ufi003/blob/main/docs/'+link+')')
 guide=guide.replace('(../README.md)','(https://github.com/kzeng/ufi003)')
 entries={'docs/07-panel.md':guide.encode(),'panel/dist/'+out.name:out.read_bytes()}
 entries['docs/08-tunnel.md']=(ROOT.parent/'docs/08-tunnel.md').read_bytes()
 sources=['Open-USB.cmd','usb.py','package.py','go.mod','main.go','main_test.go','stats.go','tasks.go','scripts.go','scripts_test.go',
          'web/index.html','web/app.js','web/style.css']+['setup/'+n for n in files]
 for path in sources:entries['panel/'+path]=(ROOT/path).read_bytes()
 entries['SHA256SUMS.txt']=''.join(f'{sha(b)}  {n}\n' for n,b in entries.items()).encode()
 archive=DIST/'UFI003-Management.zip'
 with zipfile.ZipFile(archive,'w',zipfile.ZIP_DEFLATED,compresslevel=1) as z:
  for n,b in entries.items():z.writestr('ufi003/'+n,b)
 with zipfile.ZipFile(archive) as z:
  if z.testzip() is not None:raise ValueError('Invalid offline kit')
 print(archive.name,archive.stat().st_size,sha(archive.read_bytes()))
parser=argparse.ArgumentParser()
parser.add_argument('role',choices=['board'])
parser.add_argument('--download',action='store_true')
args=parser.parse_args()
binaries={'frpc':dep('frp_0.72.1_linux_arm64.tar.gz','frpc'),
          'ufi003-panel':(DIST/'ufi003-panel').read_bytes(),
          'ttyd':dep('ttyd.aarch64'),
          'caddy':dep('caddy_2.11.9_linux_arm64.tar.gz','caddy')}
pack('ufi003-board-arm64',['tunnel.sh','ufi003-frpc.service','install.sh','ufi003-panel.service',
                          'ufi003-console.service','Caddyfile','start-https.sh','set-admin-key.sh','ufi003-caddy.service','python.sh','ufi003-python.service'])
