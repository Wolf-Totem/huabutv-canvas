import importlib.util
import json
from pathlib import Path
import shlex
import subprocess
import tempfile
import unittest


spec = importlib.util.spec_from_file_location('customizations', Path(__file__).with_name('check-update.py'))
tool = importlib.util.module_from_spec(spec)
spec.loader.exec_module(tool)


class OverlayInputsTests(unittest.TestCase):
    def test_release_overlays_explicitly_replace_migrators_and_ship_gway(self):
        scripts = Path(__file__).resolve().parents[1]
        binaries = {'huabutv-backend', 'migrate-schema', 'migrate-sqlite-postgres'}
        for recipe, extra in [('media-extension/Dockerfile', {'canvas-media-cache', 'canvas-media-migrate'}),
                              ('payment-extension/Dockerfile.backend', set())]:
            with self.subTest(recipe=recipe):
                expected = {('--chmod=755', name, '/usr/local/bin/' + name) for name in binaries | extra}
                expected.add(('--chmod=644', 'gway.yingce-plugin', '/app/plugin-packages/gway.yingce-plugin'))
                lines = (scripts / recipe).read_text().splitlines()
                copies = {tuple(shlex.split(line)[1:]) for line in lines if line.startswith('COPY ')}
                self.assertEqual(copies, expected)


class UpdateProtectionTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name) / 'repo'
        self.root.mkdir()
        self.snapshot = Path(self.temp.name) / 'snapshot'
        subprocess.run(['git', 'init', '--quiet', str(self.root)], check=True)
        self.original = 'package app\n\nfunc Existing() string { return "official" }\n'
        self.custom = self.original.replace('official', 'custom')
        self.file = self.root / 'backend/internal/app/payment.go'
        tool.save(self.file, self.original)
        self.removed = self.root / 'web/src/extensions/media-delivery/removed.ts'
        self.extension = self.root / 'web/src/extensions/media-delivery/extension.ts'
        tool.save(self.removed, 'export const obsolete = true;\n')
        tool.git(self.root, 'add', '.')
        tool.git(self.root, '-c', 'user.name=Test', '-c', 'user.email=test@example.invalid', 'commit', '-qm', 'baseline')
        tool.save(self.file, self.custom)
        tool.save(self.extension, 'export const enabled = true;\n')
        self.removed.unlink()
        tool.save(self.root / '.env', 'SECRET=never-export\n')
        tool.snapshot(self.root, self.snapshot)

    def manifest(self):
        return tool.load_snapshot(self.snapshot)

    def select(self, *names):
        selected = Path(self.temp.name) / 'selected.txt'
        tool.save(selected, '\n'.join(names) + '\n')
        return selected

    def test_exact_preserved_and_no_secrets(self):
        manifest = self.manifest()
        self.assertEqual(manifest['format'], 2)
        self.assertEqual(len(manifest['files']), 3)
        self.assertEqual({tool.state(self.root, e) for e in manifest['files']}, {'PRESERVED'})
        self.assertFalse((self.snapshot / 'current/.env').exists())
        self.assertEqual(tool.check(self.root, self.snapshot, None), 0)

    def test_detect_and_restore_overwritten_missing_and_reintroduced(self):
        tool.save(self.file, self.original)
        self.extension.unlink()
        tool.save(self.removed, 'export const obsolete = true;\n')
        rows = {e['path']: tool.state(self.root, e) for e in self.manifest()['files']}
        self.assertEqual(set(rows.values()), {'OVERWRITTEN', 'MISSING'})
        selected = self.select(*rows)
        tool.restore(self.root, self.snapshot, selected, False)
        self.assertEqual(self.file.read_text(), self.original)
        tool.restore(self.root, self.snapshot, selected, True)
        self.assertEqual(tool.check(self.root, self.snapshot, None), 0)

    def test_upstream_edits_refuse_entire_restore(self):
        tool.save(self.file, self.original + '// upstream change\n')
        self.extension.unlink()
        with self.assertRaisesRegex(ValueError, 'manual merge'):
            tool.restore(self.root, self.snapshot, self.select('backend/internal/app/payment.go', self.extension.relative_to(self.root).as_posix()), True)
        self.assertFalse(self.extension.exists())
        self.assertIn('// upstream change', self.file.read_text())

    def test_snapshot_tampering_and_unsafe_paths_rejected(self):
        tool.save(self.snapshot / 'current/backend/internal/app/payment.go', 'tampered\n')
        with self.assertRaisesRegex(ValueError, 'hash mismatch'):
            self.manifest()
        for path in ['../outside', '/absolute', 'C:/outside', 'backend\\outside']:
            with self.assertRaises(ValueError):
                tool.path_in(self.root, path)

    def test_crlf_normalized_and_unlisted_path_rejected(self):
        self.file.write_bytes(self.custom.replace('\n', '\r\n').encode())
        self.assertEqual(tool.check(self.root, self.snapshot, None), 0)
        with self.assertRaisesRegex(ValueError, 'select at least'):
            tool.restore(self.root, self.snapshot, self.select('.env'), True)

    def test_patch_for_retired_path_cannot_be_applied_under_allowed_filename(self):
        manifest = self.manifest()
        entry = next(e for e in manifest['files'] if e['path'] == 'backend/internal/app/payment.go')
        retired = 'backend/internal/app/agent_site.go'
        patch = tool.make_patch(retired, None, 'package app\n')
        entry['patchSHA256'] = tool.digest(patch)
        tool.save(self.snapshot / 'patches' / (entry['path'] + '.patch'), patch)
        tool.save(self.snapshot / 'manifest.json', json.dumps(manifest))
        tool.save(self.file, self.original)
        with self.assertRaisesRegex(ValueError, 'patch mismatch'):
            tool.restore(self.root, self.snapshot, self.select(entry['path']), True)
        self.assertFalse((self.root / retired).exists())
        self.assertEqual(self.file.read_text(), self.original)

    def test_independent_payment_source_and_build_tools_are_exported(self):
        names = ['backend/extensions/payment-huifu/huifu.go',
                 'plugin-packages/gway/manifest.json',
                 'web/src/services/api/auth.ts',
                 'backend/internal/repository/payment_test.go',
                 'backend/internal/repository/agent_limits_test.go',
                 'backend/internal/repository/cloud_agent_canvas_test.go',
                 'backend/internal/repository/cloud_agent_conversations_test.go',
                 'backend/internal/repository/cloud_agent_lifecycle_race_test.go',
                 'backend/internal/repository/finance_billing_pools_test.go',
                 'backend/internal/repository/finance_terminal_test.go',
                 'backend/internal/repository/wallet_history_test.go',
                 'web/test/welcome-contributors.test.ts',
                 'backend/internal/app/retired_video_billing_test.go',
                 'backend/internal/database/huabu_legacy_cost_migration.go',
                 'scripts/media-extension/Dockerfile',
                 'scripts/payment-extension/Dockerfile.backend',
                 'scripts/mcp-extension/Dockerfile',
                 'backend/cmd/huabu-mcp/main.go',
                 'backend/internal/mcpserver/portal_index.html',
                 'backend/internal/handler/mcp_bridge.go',
                 'web/src/extensions/third-party-mcp/third-party-mcp-page.tsx',
                 'web/src/extensions/third-party-mcp/third-party-mcp.css',
                 'web/src/router.tsx']
        for name in names:
            tool.save(self.root / name, '// recovery source\n')
        snapshot = Path(self.temp.name) / 'expanded-snapshot'
        tool.snapshot(self.root, snapshot)
        exported = {entry['path'] for entry in tool.load_snapshot(snapshot)['files']}
        self.assertTrue(set(names).issubset(exported))
        self.assertNotIn('.env', exported)
        self.assertFalse(tool.scoped('backend/extensions/.local/secret.json'))

    def test_pre_cleanup_snapshot_cannot_restore_even_a_shared_host_file(self):
        manifest = self.manifest()
        manifest['format'] = 1
        tool.save(self.snapshot / 'manifest.json', json.dumps(manifest))
        tool.save(self.file, self.original)
        selection = self.select('backend/internal/app/payment.go')
        for apply in (False, True):
            with self.assertRaisesRegex(ValueError, 'create a new snapshot'):
                tool.restore(self.root, self.snapshot, selection, apply)
            self.assertEqual(self.file.read_text(), self.original)

    def test_retired_paths_excluded_and_rejected_on_load(self):
        retired = ['backend/internal/app/agent_site.go', 'backend/extensions/storyboarddirect/direct.go',
                   'web/agent.html', 'web/vite.agent.config.ts', 'web/src/pages/agent-console/index.tsx',
                   'web/scripts/agent-payments-e2e.mjs', 'scripts/customization/upgrade-custom-release.py',
                   'scripts/payment-extension/verify-quantity-production.py', 'web/dist/assets/generated.js',
                   'backend/internal/app/reference_video_billing_basis.go', 'backend/internal/app/logical_model_quote.go',
                   'backend/internal/app/model_capability_validate.go', 'backend/internal/app/credit_cost.go',
                   'backend/internal/model/credit_cost.go', 'backend/internal/app/model_sync_worker.go',
                   'web/src/pages/admin/components/channel-model-price-tier-form.ts',
                   'web/src/pages/admin/components/credit-cost-fields.tsx', 'web/test/reference-video-billing.test.ts']
        for name in retired:
            tool.save(self.root / name, 'retired\n')
        saved = Path(self.temp.name) / 'retained'
        tool.snapshot(self.root, saved)
        manifest = tool.load_snapshot(saved)
        self.assertTrue(set(retired).isdisjoint(entry['path'] for entry in manifest['files']))
        manifest['files'].append({'path': retired[0]})
        tool.save(saved / 'manifest.json', json.dumps(manifest))
        with self.assertRaisesRegex(ValueError, 'outside retained'):
            tool.restore(self.root, saved, self.select(retired[0]), True)

    def test_restore_overwritten_crlf_checkout(self):
        self.file.write_bytes(self.original.replace('\n', '\r\n').encode())
        selected = self.select('backend/internal/app/payment.go')
        tool.restore(self.root, self.snapshot, selected, False)
        self.assertEqual(self.file.read_bytes(), self.original.replace('\n', '\r\n').encode())
        tool.restore(self.root, self.snapshot, selected, True)
        self.assertEqual(self.file.read_text(), self.custom)

    def test_root_development_and_brand_rules_are_preserved_without_credentials(self):
        for name in ['README.md', 'AGENTS.md', '.gitignore']:
            self.assertTrue(tool.scoped(name), name)
            tool.save(self.root / name, 'Project rules\n')
        self.assertFalse(tool.scoped('.github/huabutv-r2.txt'))
        self.assertFalse(tool.scoped('.env'))
        expanded = Path(self.temp.name) / 'root-snapshot'
        tool.snapshot(self.root, expanded)
        names = {item['path'] for item in tool.load_snapshot(expanded)['files']}
        self.assertTrue({'README.md', 'AGENTS.md', '.gitignore'}.issubset(names))

    def test_dynamic_branding_and_outbound_user_agent_paths_are_tracked(self):
        tracked = [
            'AGENTS.md',
            'backend/builtin/embed.go',
            'backend/builtin/short-drama-workflow/SKILL.md',
            'backend/builtin/short-drama-workflow/references/canvas-execution.md',
            'backend/cmd/server/main.go',
            'backend/internal/app/appearance.go',
            'backend/internal/app/protocol_registry.go',
            'backend/internal/handler/custom_proxy.go',
            'backend/internal/outbound/outbound.go',
            'backend/internal/skills/service.go',
            'backend/internal/skills/skills_builtin.go',
            'web/src/components/channel-headers-editor.tsx',
            'web/src/pages/admin/channels/channel-website-dialog.tsx',
            'web/src/stores/use-appearance-store.ts',
        ]
        for name in tracked:
            self.assertTrue(tool.scoped(name), name)
            tool.save(self.root / name, '// dynamic brand customization\n')
        expanded = Path(self.temp.name) / 'brand-snapshot'
        tool.snapshot(self.root, expanded)
        exported = {entry['path'] for entry in tool.load_snapshot(expanded)['files']}
        self.assertTrue(set(tracked).issubset(exported))


if __name__ == '__main__':
    unittest.main()
