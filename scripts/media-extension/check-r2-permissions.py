"""Check configured S3 ListBucket permission without printing credentials or signed URLs."""
import argparse
import datetime
import hashlib
import hmac
import json
from pathlib import Path
import urllib.error
import urllib.parse
import urllib.request
import xml.etree.ElementTree as ET


def main():
    p=argparse.ArgumentParser();p.add_argument('--target',required=True);o=p.parse_args()
    d=json.loads(Path(o.target).read_text(encoding='utf-8-sig'))
    now=datetime.datetime.now(datetime.timezone.utc);stamp=now.strftime('%Y%m%dT%H%M%SZ');day=stamp[:8]
    u=urllib.parse.urlsplit(d['endpoint']);host=u.netloc;region=d.get('region','auto')
    path='/'+urllib.parse.quote(d['bucket'],safe='');query='list-type=2&max-keys=1'
    payload=hashlib.sha256(b'').hexdigest()
    headers={'host':host,'x-amz-content-sha256':payload,'x-amz-date':stamp}
    signed=';'.join(sorted(headers));canonical=''.join(k+':'+headers[k]+'\n' for k in sorted(headers))
    request='GET\n'+path+'\n'+query+'\n'+canonical+'\n'+signed+'\n'+payload
    scope=day+'/'+region+'/s3/aws4_request'
    to_sign='AWS4-HMAC-SHA256\n'+stamp+'\n'+scope+'\n'+hashlib.sha256(request.encode()).hexdigest()
    key=('AWS4'+d['accessKeySecret']).encode()
    for part in [day,region,'s3','aws4_request']:key=hmac.new(key,part.encode(),hashlib.sha256).digest()
    signature=hmac.new(key,to_sign.encode(),hashlib.sha256).hexdigest()
    headers['Authorization']='AWS4-HMAC-SHA256 Credential='+d['accessKeyId']+'/'+scope+', SignedHeaders='+signed+', Signature='+signature
    req=urllib.request.Request(d['endpoint']+path+'?'+query,headers=headers)
    try: response=urllib.request.urlopen(req,timeout=30)
    except urllib.error.HTTPError as error:response=error
    with response:
        body=response.read();code='';message=''
        if response.status!=200:
            try:
                root=ET.fromstring(body);code=root.findtext('Code');message=root.findtext('Message')
            except ET.ParseError:code='non-xml-error'
        print(json.dumps({'status':response.status,'code':code,'message':message,'bucket':d['bucket']}))
        return 0 if response.status == 200 else 1


if __name__=='__main__':raise SystemExit(main())
