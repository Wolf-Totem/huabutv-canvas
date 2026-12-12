"""Inspect the selected R2 bucket and configure media CORS without exposing secrets."""
import argparse
import json
import os
import shutil
import subprocess
from pathlib import Path
import tarfile
import urllib.request
import urllib.error

def credentials(archive):
    values = {}
    with tarfile.open(archive) as tar:
        for member in tar.getmembers():
            if member.name.endswith('/r2.env') or member.name.endswith('/cloudflare-api-token.txt'):
                for line in tar.extractfile(member).read().decode('utf-8-sig').splitlines():
                    if '=' in line and not line.lstrip().startswith('#'):
                        k,v=line.split('=',1); values[k.strip().removeprefix('export ')]=v.strip().strip('"\'')
    return values

def main():
    p=argparse.ArgumentParser();p.add_argument('--secrets',required=True);p.add_argument('--bucket');p.add_argument('--domain',default='m.huabu.app');p.add_argument('--public-base-url',default='https://huabu.app');p.add_argument('--output');p.add_argument('--apply-cors',action='store_true');p.add_argument('--upload-probe',action='store_true');o=p.parse_args()
    if o.output and Path(o.output).exists():
        raise SystemExit('Existing private target preserved; omit --output when updating CORS, or use a separate new target path')
    keys=credentials(o.secrets); account=keys['R2_ACCOUNT_ID'];token=keys.get('CLOUDFLARE_API_TOKEN') or keys.get('CF_API_TOKEN')
    def api(path,method='GET',body=None):
        req=urllib.request.Request('https://api.cloudflare.com/client/v4/accounts/'+account+path,data=None if body is None else json.dumps(body).encode(),method=method,headers={'Authorization':'Bearer '+token,'Content-Type':'application/json'})
        try:
            with urllib.request.urlopen(req,timeout=30) as r:data=json.load(r)
        except urllib.error.HTTPError as e:
            if e.code==404 and method=='GET' and path.endswith(('/cors','/lifecycle')):return None
            raise SystemExit('Cloudflare API rejected '+method+' '+path+' status '+str(e.code)) from None
        if not data.get('success'):raise SystemExit('Cloudflare API returned failure')
        return data.get('result')
    listing=api('/r2/buckets');buckets=listing.get('buckets',[]) if isinstance(listing,dict) else listing
    names=[x['name'] for x in buckets];print(json.dumps({'buckets':names},ensure_ascii=False))
    chosen=o.bucket
    if not chosen:
        for b in names:
            d=api('/r2/buckets/'+b+'/domains/custom'); domains=d.get('domains',[]) if isinstance(d,dict) else d
            print(json.dumps({'bucket':b,'domains':domains},ensure_ascii=False))
            if any(x.get('domain')==o.domain and x.get('enabled') for x in domains):
                chosen=b
                break
    if not chosen:raise SystemExit('No confirmed bucket/domain match; no changes made')
    domains=api('/r2/buckets/'+chosen+'/domains/custom');print(json.dumps({'selectedBucket':chosen,'customDomains':domains},ensure_ascii=False))
    attached=domains.get('domains',[]) if isinstance(domains,dict) else domains
    if not any(d.get('domain')==o.domain and d.get('enabled') for d in attached):
        raise SystemExit('Selected bucket does not have the enabled media domain')
    if o.apply_cors:
        before={'cors':api('/r2/buckets/'+chosen+'/cors'),'lifecycle':api('/r2/buckets/'+chosen+'/lifecycle')}
        backup=Path(o.output).parent/'cloudflare-rules-before.json' if o.output else Path('cloudflare-rules-before.json')
        backup.parent.mkdir(parents=True,exist_ok=True)
        if not backup.exists():backup.write_text(json.dumps(before,indent=2),encoding='utf-8')
        api('/r2/buckets/'+chosen+'/cors','PUT',{'rules':[{'allowed':{'origins':['*'],'methods':['GET','HEAD','PUT','POST','DELETE'],'headers':['*']},'exposeHeaders':['ETag','Accept-Ranges','Content-Range','Content-Length','Content-Disposition'],'maxAgeSeconds':3600}]})
        print('Media CORS configured; anonymous write/delete authorization was not granted')
    if o.upload_probe:
        directory=Path(o.output).parent if o.output else Path('.local/media-extension')
        directory.mkdir(parents=True,exist_ok=True)
        probe=directory/'probe.bin';probe.write_bytes(b'huabutv media route probe\n')
        env=dict(os.environ,CLOUDFLARE_API_TOKEN=token,CLOUDFLARE_ACCOUNT_ID=account,WRANGLER_SEND_METRICS='false')
        result=subprocess.run([shutil.which('npx'),'--yes','wrangler','r2','object','put',chosen+'/open-ai-canvas/_media/probe.bin','--file',str(probe),'--remote','--content-type','application/octet-stream','--cache-control','no-store'],env=env,capture_output=True,text=True,encoding='utf-8',errors='replace')
        log=directory/'wrangler-probe.log';log.write_text(result.stdout+'\n'+result.stderr,encoding='utf-8');log.chmod(0o600)
        if result.returncode:raise SystemExit('Wrangler probe upload failed; inspect private log')
        print('Probe object uploaded with authenticated Cloudflare CLI')
    if o.output:
        config={'enabled':True,'provider':'s3','s3Preset':'r2','region':'auto','endpoint':'https://'+account+'.r2.cloudflarestorage.com','bucket':chosen,'cdnBaseUrl':'https://'+o.domain,'pathPrefix':'open-ai-canvas','accessKeyId':keys['R2_ACCESS_KEY_ID'],'accessKeySecret':keys['R2_SECRET_ACCESS_KEY'],'cdnAuthMode':'public','requireCDN':True,'allowUserS3':False,'publicBaseUrl':o.public_base_url}
        target=Path(o.output);target.parent.mkdir(parents=True,exist_ok=True)
        with open(target,'x',encoding='utf-8',opener=lambda name,flags:os.open(name,flags,0o600)) as out:
            json.dump(config,out)
        print('Private target configuration saved')

if __name__=='__main__':main()
