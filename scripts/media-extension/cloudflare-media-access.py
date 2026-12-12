"""Disable Browser Integrity Check only for the confirmed media hostname."""
import argparse
import importlib.util
import json
from pathlib import Path
import re
import urllib.error
import urllib.request


def main():
    p=argparse.ArgumentParser();p.add_argument('--secrets',required=True);p.add_argument('--token-file');p.add_argument('--domain',default='m.huabu.app');p.add_argument('--bucket',default='huabutv');p.add_argument('--apply',action='store_true');o=p.parse_args()
    spec=importlib.util.spec_from_file_location('r2config',Path(__file__).with_name('cloudflare-r2.py'));module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
    d=module.credentials(o.secrets);account_token=d.get('CLOUDFLARE_API_TOKEN') or d.get('CF_API_TOKEN')
    token=account_token
    if o.token_file:
        raw=Path(o.token_file).read_text(encoding='utf-8-sig').strip()
        candidates=set(re.findall(r'cfat_[A-Za-z0-9_-]+',raw))
        if not candidates:
            candidates=set(re.findall(r'(?:Bearer\s+|(?:CLOUDFLARE_API_TOKEN|CF_API_TOKEN)\s*=\s*[\"\']?)([A-Za-z0-9_-]{20,})',raw))
        if not candidates and re.fullmatch(r'[A-Za-z0-9_-]{20,}',raw):candidates={raw}
        if len(candidates)!=1:raise SystemExit('Expected exactly one API token in the private file; no token contents emitted')
        token=candidates.pop()
    def api(path,method='GET',body=None,optional=False,credential=None):
        req=urllib.request.Request('https://api.cloudflare.com/client/v4'+path,method=method,data=None if body is None else json.dumps(body).encode(),headers={'Authorization':'Bearer '+(credential or token),'Content-Type':'application/json'})
        try:r=urllib.request.urlopen(req,timeout=30)
        except urllib.error.HTTPError as error:r=error
        with r:
            data=json.load(r)
            if optional and r.status==404:return None
            if not data.get('success'):raise SystemExit(json.dumps({'operation':method,'status':r.status,'errors':data.get('errors')}))
            return data.get('result')
    # R2 metadata and zone rule management may deliberately use separate scoped tokens.
    domains=api('/accounts/'+d['R2_ACCOUNT_ID']+'/r2/buckets/'+o.bucket+'/domains/custom',credential=account_token)['domains']
    domain=next((x for x in domains if x['domain']==o.domain and x['enabled']),None)
    if not domain:raise SystemExit('Confirmed enabled media domain missing')
    base='/zones/'+domain['zoneId']+'/rulesets'
    current=api(base+'/phases/http_config_settings/entrypoint',optional=True)
    print(json.dumps({'domain':o.domain,'existingRules':len((current or {}).get('rules',[]))}))
    if not o.apply:return
    backup=Path('.local/media-extension/media-config-rules-before.json');backup.parent.mkdir(parents=True,exist_ok=True)
    if not backup.exists():backup.write_text(json.dumps(current,indent=2),encoding='utf-8')
    rule={'ref':'huabutv_r2_media_bic','description':'Allow browser and server media reads on the R2 media hostname','expression':'(http.host eq "'+o.domain+'")','action':'set_config','action_parameters':{'bic':False},'enabled':True}
    if current:
        existing=next((x for x in current.get('rules',[]) if x.get('ref')==rule['ref']),None)
        if existing:api(base+'/'+current['id']+'/rules/'+existing['id'],'PATCH',rule)
        else:api(base+'/'+current['id']+'/rules','POST',rule)
    else:api(base,'POST',{'name':'Media hostname settings','kind':'zone','phase':'http_config_settings','rules':[rule]})
    verified=api(base+'/phases/http_config_settings/entrypoint')
    actual=next((x for x in verified.get('rules',[]) if x.get('ref')==rule['ref']),None)
    if not actual or actual.get('enabled') is not True or actual.get('expression')!=rule['expression'] or actual.get('action_parameters',{}).get('bic') is not False:
        raise SystemExit('Configuration rule readback failed')
    print('Verified: Browser Integrity Check disabled only for the confirmed media hostname')


if __name__=='__main__':main()
