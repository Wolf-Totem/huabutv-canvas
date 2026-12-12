"""Read back a completed R2 migration against current Canvas bindings and public object bytes."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import sys
from urllib.error import HTTPError
from urllib.parse import quote, urlsplit
from urllib.request import Request, build_opener

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / 'customization'))
from deployment import NoRedirect, admin_session, api, deployment_arguments, read_sql


APP_UA = 'CanvasViewport/1.0 (+https://github.com/ddcat-ai/open-ai-canvas)'
PROBE_BYTES = b'huabutv media route probe\n'


def request(url, method='GET', headers=None):
    req = Request(url, method=method, headers={'User-Agent': APP_UA, **(headers or {})})
    try:
        return build_opener(NoRedirect()).open(req, timeout=60)
    except HTTPError as error:
        return error


def verify_objects(report, rows, cdn):
    for rid, item in report['items'].items():
        row = rows.get(rid)
        if (item['state'] != 'switched' or not row or row['bucket'] != report['bucket']
                or row['endpoint'] != report['endpoint'] or row['object_key'] != item['targetKey']
                or row['size'] != item['source']['size']):
            raise RuntimeError('migration binding mismatch for ' + rid)
        # Historical reports can contain the former CDN hostname. The bucket and
        # object key identify the object on the currently configured public CDN.
        url = cdn.rstrip('/') + '/' + quote(row['object_key'])
        with request(url) as response:
            if response.status != 200:
                raise RuntimeError(f'R2 resource {rid} returned HTTP {response.status}')
            size = 0
            digest = hashlib.sha256()
            while block := response.read(1 << 20):
                size += len(block)
                digest.update(block)
        if size != row['size'] or digest.hexdigest() != item['sha256']:
            raise RuntimeError('R2 resource checksum mismatch for ' + rid)


def verify_probe(url, origin):
    with request(url, headers={'Origin': origin}) as response:
        if (response.status != 200 or response.read(len(PROBE_BYTES) + 1) != PROBE_BYTES or
                response.headers.get('Access-Control-Allow-Origin') not in ('*', origin)):
            raise RuntimeError('public R2 probe or CORS check failed')
    headers = {'Origin': origin, 'Access-Control-Request-Method': 'PUT',
               'Access-Control-Request-Headers': 'content-type,range,if-match'}
    with request(url, 'OPTIONS', headers) as response:
        if (response.status not in (200, 204) or 'PUT' not in response.headers.get('Access-Control-Allow-Methods', '')
                or response.headers.get('Access-Control-Allow-Origin') not in ('*', origin)):
            raise RuntimeError('R2 CORS preflight failed')


def verify_relay(origin, rid):
    # Use the owner's existing session and the saved policy. Range probes do not
    # need to change storage settings or manufacture a session in the database.
    cookie = os.environ.get('CANVAS_USER_SESSION')
    if not cookie:
        raise ValueError('set CANVAS_USER_SESSION for the owner of --relay-resource')
    payload = json.dumps([{'resourceId': rid, 'purpose': 'display', 'variant': 'original'}]).encode()
    req = Request(origin + '/api/resources/access', data=payload, headers={
        'Content-Type': 'application/json', 'Cookie': 'open_ai_canvas_session=' + cookie})
    with build_opener(NoRedirect()).open(req, timeout=30) as response:
        result = json.load(response)
    if result.get('code') != 0:
        raise RuntimeError('resource access API failed')
    relay = result['data']['items'][0]['access']['relayUrl']
    if not relay.startswith('/api/public/resources/'):
        raise RuntimeError('signed relay URL missing')
    first = None
    for method in ('HEAD', 'GET', 'GET'):
        with request(origin + relay, method, {'Range': 'bytes=0-1023'}) as response:
            content = response.read(1025)
            if response.status != 206 or response.headers.get('Content-Length') != '1024':
                raise RuntimeError('relay range probe failed')
            if method == 'HEAD' and content:
                raise RuntimeError('relay HEAD returned a body')
            if method == 'GET':
                if len(content) != 1024 or first is not None and content != first:
                    raise RuntimeError('relay range content mismatch')
                first = content


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    deployment_arguments(parser)
    parser.add_argument('--manifest', required=True, type=Path, help='completed canvas-media-migrate report')
    parser.add_argument('--relay-resource', help='also check HEAD and repeat range reads on a resource of at least 1024 bytes')
    args = parser.parse_args()
    report = json.loads(args.manifest.read_bytes())
    if report['completed'] is not True:
        raise RuntimeError('migration has not completed')
    cookie = admin_session()
    for path in ('/admin/settings/oss/r2', '/admin/settings/oss'):
        setting = api(args.origin, path, cookie)['setting']
        if (setting['provider'] != 's3' or setting['s3Preset'] != 'r2' or setting['bucket'] != report['bucket']
                or setting['endpoint'] != report['endpoint'] or not setting.get('hasAccessKeySecret')
                or setting.get('accessKeySecret')):
            raise RuntimeError('saved R2 configuration does not match migration target')
    policy = api(args.origin, '/resources/delivery-policy', cookie)
    cdn = setting['cdnBaseUrl'].rstrip('/')
    if (urlsplit(cdn).scheme != 'https' or policy['publicBaseUrl'].rstrip('/') != cdn
            or not policy['probeUrl'].startswith(cdn + '/') or policy['enabled'] != setting['mediaDelivery']['enabled']):
        raise RuntimeError('public media policy does not match active R2 settings')
    records = json.loads(read_sql(args.postgres_container, """
        SELECT coalesce(json_agg(t),'[]'::json) FROM
        (SELECT id, bucket, endpoint, object_key, size FROM resources WHERE status='ready' AND provider='s3') t
    """))
    verify_objects(report, {r['id']: r for r in records}, cdn)
    verify_probe(policy['probeUrl'], args.origin)
    if args.relay_resource:
        verify_relay(args.origin, args.relay_resource)
    print(json.dumps({'bucket': report['bucket'], 'verifiedObjects': len(report['items']),
                      'publicProbe': True, 'relayChecked': bool(args.relay_resource)}))


if __name__ == '__main__':
    main()
