import hashlib
import importlib.util
import io
from pathlib import Path
import unittest
from unittest.mock import patch


spec = importlib.util.spec_from_file_location('verifier', Path(__file__).with_name('verify-migrated-production.py'))
verifier = importlib.util.module_from_spec(spec)
spec.loader.exec_module(verifier)


class MigrationVerificationTests(unittest.TestCase):
    def setUp(self):
        payload = b'migrated'
        self.item = {'state': 'switched', 'targetKey': 'my dir/file.mp4', 'source': {'size': len(payload)},
                     'sha256': hashlib.sha256(payload).hexdigest(), 'url': 'https://old.invalid/file'}
        self.report = {'bucket': 'test', 'endpoint': 'https://storage.invalid', 'items': {'rid': self.item}}
        self.row = {'bucket': 'test', 'endpoint': self.report['endpoint'], 'size': len(payload),
                    'object_key': self.item['targetKey']}
        self.response = io.BytesIO(payload)
        self.response.status = 200

    def test_current_cdn_and_exact_migrated_bytes(self):
        with patch.object(verifier, 'request', return_value=self.response) as request:
            verifier.verify_objects(self.report, {'rid': self.row}, 'https://media.invalid')
            request.assert_called_once_with('https://media.invalid/my%20dir/file.mp4')

    def test_wrong_target_or_missing_resource_fails_before_download(self):
        with patch.object(verifier, 'request') as request:
            for rows in ({}, {'rid': dict(self.row, endpoint='https://other.invalid')}):
                with self.assertRaisesRegex(RuntimeError, 'binding mismatch'):
                    verifier.verify_objects(self.report, rows, 'https://media.invalid')
            request.assert_not_called()

    def test_wrong_bytes_with_the_expected_size_are_rejected(self):
        self.item['sha256'] = '0' * 64
        with patch.object(verifier, 'request', return_value=self.response):
            with self.assertRaisesRegex(RuntimeError, 'checksum mismatch'):
                verifier.verify_objects(self.report, {'rid': self.row}, 'https://media.invalid')


if __name__ == '__main__':
    unittest.main()
