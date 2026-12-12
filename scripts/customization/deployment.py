"""Operator inputs shared by payment and R2 scripts in the scripts/ tree."""
import argparse
import json
import os
import subprocess
import urllib.error
import urllib.parse
import urllib.request


def origin(value):
    parsed = urllib.parse.urlsplit(value)
    if (not parsed.hostname or parsed.username is not None or parsed.password is not None
            or parsed.path not in ('', '/') or parsed.query or parsed.fragment
            or not (parsed.scheme == 'https' or
                    parsed.scheme == 'http' and parsed.hostname in ('localhost', '127.0.0.1', '::1'))):
        raise argparse.ArgumentTypeError('use an HTTPS application origin or loopback HTTP origin')
    return value.rstrip('/')


def deployment_arguments(parser):
    parser.add_argument('--origin', type=origin, default='https://huabu.app',
                        help='Canvas origin. Set CANVAS_ADMIN_SESSION to an existing admin session cookie value.')
    parser.add_argument('--postgres-container', default='open-ai-canvas-postgres-1',
                        help='local deployment PostgreSQL container with POSTGRES_USER and POSTGRES_DB')


def admin_session():
    cookie = os.environ.get('CANVAS_ADMIN_SESSION', '').strip()
    if not cookie:
        raise ValueError('set CANVAS_ADMIN_SESSION to the value of open_ai_canvas_session')
    return cookie


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def api(base, route, cookie, *, method='GET', package=None):
    headers = {'Cookie': 'open_ai_canvas_session=' + cookie}
    if package is not None:
        headers['Content-Type'] = 'application/octet-stream'
    req = urllib.request.Request(base + '/api' + route, headers=headers, data=package, method=method)
    try:
        with urllib.request.build_opener(NoRedirect()).open(req, timeout=90) as response:
            result = json.load(response)
    except urllib.error.HTTPError as error:
        raise RuntimeError(f'{method} {route} returned HTTP {error.code}') from None
    if result.get('code') != 0:
        raise RuntimeError(f'{method} {route} returned application code {result.get("code")}')
    return result['data']


def read_sql(container, query):
    command = ['docker', 'exec', '-i', '-e', 'PGOPTIONS=-c default_transaction_read_only=on',
               container, 'sh', '-ec', 'exec psql -XqAt -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"']
    return subprocess.run(command, input=query, text=True, encoding='utf-8',
                          stdout=subprocess.PIPE, check=True).stdout.strip()
