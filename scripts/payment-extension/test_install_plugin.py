import argparse
import hashlib
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
import zipfile


script = Path(__file__).with_name('install-plugin.py')
spec = importlib.util.spec_from_file_location('install_plugin', script)
installer = importlib.util.module_from_spec(spec)
spec.loader.exec_module(installer)


class InstallTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        work = Path(temp.name)
        self.package = work / 'new.yingce-plugin'
        self.plugin_id = 'huabu-payment-huifu-overseas'
        self.version = installer.VERSIONS[self.plugin_id]
        self.manifest = {'id': self.plugin_id, 'version': self.version}
        with zipfile.ZipFile(self.package, 'w') as out:
            out.writestr('manifest.json', json.dumps(self.manifest))
        self.old_package = b'prior package'
        old_hash = hashlib.sha256(self.old_package).hexdigest()
        self.old = {'id': self.plugin_id, 'manifest': {'version': '1.0.0'}, 'packageSha256': old_hash,
                    'packagePath': old_hash + '.yingce-plugin'}
        packages = work / 'plugin-packages'
        packages.mkdir()
        (packages / self.old['packagePath']).write_bytes(self.old_package)
        (work / '.settings-key').write_bytes(b'test key')
        self.other = {'id': 'other', 'manifest': {'version': '1.0.0'}}
        self.registry = work / 'plugin_registry.json'
        self.registry.write_text(json.dumps([self.old, self.other]))
        self.args = argparse.Namespace(package=self.package, data_dir=work, backup=work, postgres_container='test', origin='http://localhost')
        self.enterContext(patch.object(installer, 'admin_session', return_value='test-session'))
        self.enterContext(patch.object(installer, 'permissions', return_value=(100, 101, 0o600)))
        self.enterContext(patch.object(installer, 'read_sql', return_value='[]'))

    def fake_api(self, origin, path, cookie, **kw):
        if path == '/admin/plugins':
            return {'plugins': [{'manifest': {'id': self.plugin_id, **self.old['manifest']},
                                 'sha256': self.old['packageSha256'], 'status': 'enabled'}]}
        self.assertEqual(path, '/plugins')
        self.assertEqual(kw['method'], 'POST')
        self.assertEqual(kw['package'], self.package.read_bytes())
        digest = hashlib.sha256(kw['package']).hexdigest()
        self.registry.write_text(json.dumps([{'id': self.plugin_id, 'manifest': self.manifest, 'packageSha256': digest}, self.other]))
        return {'plugin': {'manifest': self.manifest, 'sha256': digest, 'status': 'enabled'}}

    def test_pins_match_both_build_manifests(self):
        root = script.resolve().parents[2] / 'backend/extensions/payment-huifu'
        manifests = [json.loads((root / variant / 'manifest.json').read_bytes()) for variant in ('plugin', 'plugin-overseas')]
        self.assertEqual(installer.VERSIONS, {m['id']: m['version'] for m in manifests})

    def test_upgrade_backs_up_original_package_and_registry_before_upload(self):
        original = self.registry.read_bytes()
        with patch.object(installer, 'api', side_effect=self.fake_api):
            result = installer.install(self.args)
        backup = Path(result['backup'])
        self.assertEqual((backup / 'plugin_registry.json').read_bytes(), original)
        self.assertEqual((backup / self.old['packagePath']).read_bytes(), self.old_package)
        self.assertEqual(result['sha256'], hashlib.sha256(self.package.read_bytes()).hexdigest())

    def test_same_version_changed_bytes_refused_without_upload(self):
        self.old['manifest']['version'] = self.version
        self.registry.write_text(json.dumps([self.old, self.other]))
        with patch.object(installer, 'api', side_effect=self.fake_api) as api:
            with self.assertRaisesRegex(RuntimeError, 'different digest'):
                installer.install(self.args)
            self.assertEqual(api.call_count, 1)

    def test_api_rejection_preserves_backup(self):
        def reject(origin, path, cookie, **kw):
            if path == '/plugins':
                raise RuntimeError('HTTP 409')
            return self.fake_api(origin, path, cookie, **kw)
        original = self.registry.read_bytes()
        with patch.object(installer, 'api', side_effect=reject):
            with self.assertRaisesRegex(RuntimeError, 'HTTP 409'):
                installer.install(self.args)
        self.assertEqual(self.registry.read_bytes(), original)
        self.assertEqual((self.args.backup / self.plugin_id / self.old['packagePath']).read_bytes(), self.old_package)


if __name__ == '__main__':
    unittest.main()
