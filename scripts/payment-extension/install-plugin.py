"""Install one approved Huifu adapter using Canvas admin authentication and a local data backup."""
import argparse
import hashlib
import io
import json
import os
from pathlib import Path
import stat
import sys
import zipfile

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / 'customization'))
from deployment import admin_session, api, deployment_arguments, read_sql


VERSIONS = {'official-payment-huifu-jspay': '1.0.3', 'huabu-payment-huifu-overseas': '1.0.2'}
CONFIGS = "SELECT coalesce(json_agg(t ORDER BY id),'[]'::json) FROM payment_provider_configs t"


def backup_file(path, content):
    with open(path, 'xb', opener=lambda name, flags: os.open(name, flags, 0o600)) as out:
        out.write(content)


def permissions(path):
    info = path.stat()
    return info.st_uid, info.st_gid, stat.S_IMODE(info.st_mode)


def install(args):
    package = args.package.read_bytes()
    digest = hashlib.sha256(package).hexdigest()
    with zipfile.ZipFile(io.BytesIO(package)) as archive:
        manifest = json.loads(archive.read('manifest.json'))
    plugin_id, version = manifest['id'], manifest['version']
    if VERSIONS.get(plugin_id) != version or plugin_id not in VERSIONS:
        raise ValueError('package is not an approved Huifu ID and version')

    cookie = admin_session()
    registry = args.data_dir / 'plugin_registry.json'
    original = registry.read_bytes()
    before = {entry['id']: entry for entry in json.loads(original)}
    previous = before.pop(plugin_id, None)
    live = api(args.origin, '/admin/plugins', cookie)['plugins']
    active = next((p for p in live if p['manifest']['id'] == plugin_id), None)
    previous_digest = previous['packageSha256'] if previous else None
    if (active['sha256'] if active else None) != previous_digest:
        raise RuntimeError('admin API and local package registry disagree')
    if active and active['manifest']['version'] == version:
        if active['sha256'] != digest or active['status'] == 'invalid':
            raise RuntimeError('installed version has a different digest or invalid runtime')
        return {'id': plugin_id, 'version': version, 'sha256': digest, 'alreadyInstalled': True}

    owner = permissions(registry)
    if owner[2] != 0o600:
        raise RuntimeError('expected a private plugin registry (0600)')
    key = args.data_dir / '.settings-key'
    key_hash = hashlib.sha256(key.read_bytes()).digest()
    configs = read_sql(args.postgres_container, CONFIGS)
    # The backend may remove the previous payment package after a successful replacement.
    backup = args.backup.resolve(strict=True) / plugin_id
    backup.mkdir(mode=0o700)
    backup_file(backup / 'plugin_registry.json', original)
    if previous:
        filename = previous['packagePath']
        if Path(filename).name != filename:
            raise ValueError('invalid previous package filename')
        old_package = (args.data_dir / 'plugin-packages' / filename).read_bytes()
        if hashlib.sha256(old_package).hexdigest() != previous_digest:
            raise RuntimeError('previous package checksum mismatch')
        backup_file(backup / filename, old_package)

    result = api(args.origin, '/plugins', cookie, method='POST', package=package)['plugin']
    if (result['manifest']['id'], result['manifest']['version'], result['sha256']) != (plugin_id, version, digest) or result['status'] == 'invalid':
        raise RuntimeError('unexpected plugin install response')
    after = {entry['id']: entry for entry in json.loads(registry.read_bytes())}
    current = after.pop(plugin_id)
    if (current['packageSha256'] != digest or current['manifest']['version'] != version
            or current.get('withdrawn') or after != before or permissions(registry) != owner):
        raise RuntimeError('package registry readback failed')
    if read_sql(args.postgres_container, CONFIGS) != configs or hashlib.sha256(key.read_bytes()).digest() != key_hash:
        raise RuntimeError('payment configuration or settings key changed')
    return {'id': plugin_id, 'version': version, 'sha256': digest, 'backup': str(backup)}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    deployment_arguments(parser)
    parser.add_argument('--package', required=True, type=Path)
    parser.add_argument('--backup', required=True, type=Path, help='existing private backup directory')
    parser.add_argument('--data-dir', required=True, type=Path, help='host path to the backend data volume')
    print(json.dumps(install(parser.parse_args())))


if __name__ == '__main__':
    main()
