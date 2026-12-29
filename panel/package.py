"""Rebuild the offline kits from pinned upstream archives. Python 3.8+."""
from pathlib import Path
import argparse,io,hashlib,tarfile,subprocess
ROOT=Path(__file__).resolve().parent
DIST=ROOT/'dist'
SET=ROOT/'setup'
DIST.mkdir(exist_ok=True)
pins={
 'ttyd.aarch64':('tsl0922/ttyd','1.7.7','b38acadd89d1d396a0f5649aa52c539edbad07f4bc7348b27b4f4b7219dd4165'),
 'frp_0.72.1_linux_arm64.tar.gz':('fatedier/frp','v0.72.1','3e871c34999cc25a20078fe3ccd3e58c6bdd339abe7a07320c5431cb08f0ce2d'),
 'frp_0.72.1_linux_amd64.tar.gz':('fatedier/frp','v0.72.1','2cd1ea94ad059d457d52a74a5346fa7807ed196187405e834f5547df20ee4394'),
 'caddy_2.11.9_linux_amd64.tar.gz':('caddyserver/caddy','v2.11.9','5b8cb7faf8726a2028ad96a66e54e6e81e8f361bc6175e5d22bbd997cc5177fb'),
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
  subprocess.run(['curl','-fL','--retry','3','-o',str(src),f'https://github.com/{repo}/releases/download/{tag}/{name}'],check=True)
 if sha(src.read_bytes())!=h:raise ValueError('Checksum failed '+name)
 if not member:return src.read_bytes()
 with tarfile.open(src) as tar:
  info=next(x for x in tar if x.isfile() and Path(x.name).name==member)
  return tar.extractfile(info).read()
def pack(name,files):
 data={path:(SET/path).read_bytes() for path in files}
 data.update(binaries)
 for key,b in binaries.items():
  if b[:6]!=b'\x7fELF\x02\x01' or b[18:20]!=(b'\xb7\x00' if arch=='arm64' else b'\x3e\x00'):raise ValueError('Wrong architecture '+key)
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
parser=argparse.ArgumentParser()
parser.add_argument('role',choices=['board','cloud'])
parser.add_argument('--arch',choices=['amd64','arm64'],default='amd64')
parser.add_argument('--download',action='store_true')
args=parser.parse_args()
arch='arm64' if args.role=='board' else args.arch
binaries={'frpc':dep('frp_0.72.1_linux_'+arch+'.tar.gz','frpc')}
files=['tunnel.sh','ufi003-frpc.service']
if args.role=='board':
 binaries.update({'ufi003-panel':(DIST/'ufi003-panel').read_bytes(),'ttyd':dep('ttyd.aarch64')})
 pack('ufi003-board-arm64',files+['install.sh','ufi003-panel.service','ufi003-console.service'])
else:
 binaries['caddy']=dep('caddy_2.11.9_linux_'+arch+'.tar.gz','caddy')
 pack('ufi003-cloud-'+arch,files+['cloud.sh','Caddyfile','nginx.conf','ufi003-caddy.service'])
