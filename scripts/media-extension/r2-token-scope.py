"""Inspect/extend the existing R2 token's bucket scope; credentials are never printed."""
import argparse
import importlib.util
import json
import hashlib
import subprocess
import sys
import tempfile
from pathlib import Path
import urllib.error
import urllib.request


def main():
    p=argparse.ArgumentParser();p.add_argument('--secrets',required=True);p.add_argument('--apply',action='store_true');p.add_argument('--derive',action='store_true');p.add_argument('--target');o=p.parse_args()
    spec=importlib.util.spec_from_file_location('r2config',Path(__file__).with_name('cloudflare-r2.py'))
    module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
    d=module.credentials(o.secrets);token=d.get('CLOUDFLARE_API_TOKEN') or d.get('CF_API_TOKEN')
    def api(path,method='GET',body=None):
        req=urllib.request.Request('https://api.cloudflare.com/client/v4'+path,method=method,data=None if body is None else json.dumps(body).encode(),headers={'Authorization':'Bearer '+token,'Content-Type':'application/json'})
        try:r=urllib.request.urlopen(req,timeout=30)
        except urllib.error.HTTPError as error:r=error
        with r:
            data=json.load(r)
            if not data.get('success'):
                print(json.dumps({'operation':method+' token scope','status':r.status,'errors':data.get('errors')}));return None
            return data.get('result')
    if o.derive:
        if not o.target:
            p.error('--derive requires --target')
        verified=api('/accounts/'+d['R2_ACCOUNT_ID']+'/tokens/verify')
        if verified is None or verified.get('status')!='active':raise SystemExit('Existing token is not active')
        target=Path(o.target);original=json.loads(target.read_text(encoding='utf-8-sig'))
        candidate=dict(original,accessKeyId=verified['id'],accessKeySecret=hashlib.sha256(token.encode()).hexdigest())
        with tempfile.NamedTemporaryFile(mode='w', encoding='utf-8', dir=target.parent, delete=False) as out:
            probe=Path(out.name)
            json.dump(candidate,out)
        try:
            result=subprocess.run([sys.executable,str(Path(__file__).with_name('check-r2-permissions.py')),'--target',str(probe)],stdout=subprocess.PIPE,text=True,encoding='utf-8')
            check=json.loads(result.stdout)
            print(json.dumps({'derivedFromExistingAuthorizedToken':True,'S3ListStatus':check['status'],'code':check.get('code')}))
            if result.returncode or check['status']!=200:
                raise SystemExit('S3 permission check failed')
            probe.replace(target)
            print('Validated S3 credentials saved privately')
        finally:probe.unlink(missing_ok=True)
        return
    value=api('/user/tokens/'+d['R2_ACCESS_KEY_ID'])
    if value is None:value=api('/accounts/'+d['R2_ACCOUNT_ID']+'/tokens/'+d['R2_ACCESS_KEY_ID'])
    if value is None:raise SystemExit('Unable to inspect R2 token scope')
    policies=value.get('policies',[])
    print(json.dumps({'tokenFound':True,'permissionNames':[[g.get('name') for g in x.get('permission_groups',[])] for x in policies],'resourceScopes':[list(x.get('resources',{}).keys()) for x in policies]}))
    if o.apply:
        raise SystemExit('Policy modification requires inspecting the returned scope first')


if __name__=='__main__':main()
