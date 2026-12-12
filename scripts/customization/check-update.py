"""Snapshot customized source and detect overwrite after upstream updates (no runtime secrets)."""
import argparse
import collections
import datetime
import difflib
import hashlib
import json
from pathlib import Path, PurePosixPath
import subprocess


SNAPSHOT_FORMAT = 2
# Shared host files are reviewed integration points. Keep this list in step with
# the operations handbook when moving a payment, protocol or R2 integration.
SOURCE_DIRS = (
    'backend/builtin/short-drama-workflow/',
    'backend/cmd/huabu-mcp/', 'backend/cmd/huifu-maintenance/', 'backend/cmd/media-cache/', 'backend/cmd/media-migrate/',
    'backend/extensions/payment-huifu/', 'backend/extensions/paymentmeta/', 'backend/internal/mcpserver/', 'backend/internal/mediaextension/',
    'plugin-packages/gway/', 'plugin-packages/uberllm-chat/', 'scripts/mcp-extension/',
    'web/src/extensions/media-delivery/', 'web/src/extensions/third-party-mcp/',
)
SOURCE_SUFFIXES = {'.go', '.svg', '.json', '.md', '.tsx', '.ts', '.css', '.html', '.yml', '.conf'}
HOST_FILES = set("""
README.md AGENTS.md .gitignore .gitleaksignore
backend/agent-runtime/pi/agent-runtime.compaction.test.mjs
backend/agent-runtime/pi/agent-runtime.mjs
backend/builtin/embed.go
backend/cmd/migrate-sqlite-postgres/main.go
backend/cmd/migrate-sqlite-postgres/huabu_migrations.go
backend/cmd/migrate-sqlite-postgres/huabu_migrations_test.go
backend/cmd/server/main.go
backend/internal/app/agent_workspace_pages.json
backend/internal/app/appearance.go
backend/internal/app/appearance_canvas.go
backend/internal/app/appearance_test.go
backend/internal/app/cloud_agent_channels.go
backend/internal/app/cloud_agent_storyboard_skill_contract_test.go
backend/internal/app/cloud_agent_tools_skills.go
backend/internal/app/drama_export.go
backend/internal/app/finance.go
backend/internal/app/mcp_bridge.go
backend/internal/app/mcp_bridge_test.go
backend/internal/app/media_extension.go
backend/internal/app/media_extension_test.go
backend/internal/app/media_migration.go
backend/internal/app/media_r2_settings.go
backend/internal/app/model_availability.go
backend/internal/app/model_availability_test.go
backend/internal/app/outbound_alias.go
backend/internal/app/payment.go
backend/internal/app/payment_close_pending_test.go
backend/internal/app/payment_close_rpc_test.go
backend/internal/app/payment_huifu.go
backend/internal/app/payment_huifu_test.go
backend/internal/app/payment_huifu_bill.go
backend/internal/app/payment_huifu_bill_test.go
backend/internal/app/payment_huifu_maintenance.go
backend/internal/app/payment_huifu_maintenance_test.go
backend/internal/app/payment_reconciliation.go
backend/internal/app/protocol_plugins.go
backend/internal/app/protocol_registry.go
backend/internal/app/proxy_billing_pool_boundary_test.go
backend/internal/app/retired_video_billing_test.go
backend/internal/app/resource_access.go
backend/internal/app/resource_delete.go
backend/internal/app/service.go
backend/internal/app/settings.go
backend/internal/app/skills_bridge.go
backend/internal/app/task_creation.go
backend/internal/app/task_queued_channel_test.go
backend/internal/app/task_render_test.go
backend/internal/assets/access.go
backend/internal/auth/host.go
backend/internal/auth/libtv_oauth.go
backend/internal/database/agent_history_upgrade_test.go
backend/internal/database/ark_private_assets_test.go
backend/internal/database/creation_history_test.go
backend/internal/database/drama_cast_styles_import_test.go
backend/internal/database/drama_reference_controls_test.go
backend/internal/database/huabu_legacy_cost_migration.go
backend/internal/database/huabu_legacy_cost_migration_test.go
backend/internal/database/huabu_schema_test.go
backend/internal/database/migration_channel_websites_postgres_test.go
backend/internal/database/migration_channel_websites_test.go
backend/internal/database/migration_mcp_test.go
backend/internal/database/migration_team_test.go
backend/internal/database/migrations.go
backend/internal/database/migrations_test.go
backend/internal/database/site_traffic_migration_test.go
backend/internal/database/wechat_migration_test.go
backend/internal/handler/api.go
backend/internal/handler/auth_oidc.go
backend/internal/handler/custom_proxy.go
backend/internal/handler/mcp_bridge.go
backend/internal/handler/mcp_bridge_test.go
backend/internal/handler/media_extension.go
backend/internal/handler/openapi.yaml
backend/internal/handler/payment.go
backend/internal/handler/retired_extensions_test.go
backend/internal/outbound/outbound.go
backend/internal/outbound/outbound_test.go
backend/internal/protocol/gway_test.go
backend/internal/protocol/official_text_multimodal_test.go
backend/internal/repository/agent_limits_test.go
backend/internal/repository/analytics.go
backend/internal/repository/cloud_agent_canvas_test.go
backend/internal/repository/cloud_agent_conversations_test.go
backend/internal/repository/cloud_agent_lifecycle_race_test.go
backend/internal/repository/finance.go
backend/internal/repository/finance_billing_pools_test.go
backend/internal/repository/finance_terminal_test.go
backend/internal/repository/payment.go
backend/internal/repository/payment_test.go
backend/internal/repository/skills_agent.go
backend/internal/repository/wallet_history_test.go
backend/internal/service/aliases_funcs.go
backend/internal/service/aliases_mcp_bridge.go
backend/internal/service/aliases_media_extension.go
backend/internal/skills/service.go
backend/internal/skills/skill_packages_files.go
backend/internal/skills/skill_packages_github.go
backend/internal/skills/skill_writing_reader.go
backend/internal/skills/skills.go
backend/internal/skills/skills_agent.go
backend/internal/skills/skills_builtin.go
backend/internal/skills/skills_recommendations.go
backend/internal/skills/skills_seed_test.go
backend/internal/storage/settings.go
backend/payment-sdk/types.go
docs/content/docs/plugins/payment-plugin-runtime.mdx
docs/content/docs/backend/backend-database.mdx
docs/content/docs/backend/code-map.mdx
docs/content/docs/backend/http-api.mdx
docs/content/docs/backend/system-update.mdx
docs/content/docs/overview/features.mdx
docs/content/docs/progress/pending-test.mdx
docs/index.md
docs/plans/agent-platform-operations.md
docs/plans/r2-media-delivery-and-migration-plan.md
scripts/customization/check-update.py
scripts/customization/test_check_update.py
scripts/customization/deployment.py
scripts/mcp-extension/Dockerfile
scripts/mcp-extension/docker-compose.mcp.yml
scripts/mcp-extension/nginx-mcp.huabu.app.example.conf
scripts/media-extension/check-r2-permissions.py
scripts/media-extension/cloudflare-media-access.py
scripts/media-extension/cloudflare-r2.py
scripts/media-extension/Dockerfile
scripts/media-extension/r2-token-scope.py
scripts/media-extension/test_migration_verifier.py
scripts/media-extension/verify-migrated-production.py
scripts/payment-extension/build.py
scripts/payment-extension/Dockerfile.backend
scripts/payment-extension/huifu-notify-location.example.conf
scripts/payment-extension/install-plugin.py
scripts/payment-extension/test_install_plugin.py
scripts/payment-extension/verify-production.py
web/index.html
web/src/components/canvas/canvas-cloud-agent-panel.tsx
web/src/components/canvas/canvas-script-editor.tsx
web/src/components/channel-headers-editor.tsx
web/src/components/layout/workspace-sidebar-nav.tsx
web/src/components/layout/workspace-wallet-topup.tsx
web/src/components/payment/use-payment-order-flow.tsx
web/src/i18n/messages/areas/account/de-DE.ts
web/src/i18n/messages/areas/account/en-US.ts
web/src/i18n/messages/areas/account/fr-FR.ts
web/src/i18n/messages/areas/account/ja-JP.ts
web/src/i18n/messages/areas/account/zh-CN.ts
web/src/i18n/messages/areas/canvasA/de-DE.ts
web/src/i18n/messages/areas/canvasA/en-US.ts
web/src/i18n/messages/areas/canvasA/fr-FR.ts
web/src/i18n/messages/areas/canvasA/ja-JP.ts
web/src/i18n/messages/areas/canvasA/ko-KR.ts
web/src/i18n/messages/areas/canvasA/zh-CN.ts
web/src/lib/canvas/agent-appearance.ts
web/src/lib/canvas/canvas-audio-waveform.ts
web/src/lib/workspace-route-modules.ts
web/src/pages/admin/channels/channel-website-dialog.tsx
web/src/pages/admin/payments/payments-page.tsx
web/src/pages/admin/settings/storage-settings-model.ts
web/src/pages/admin/settings/storage-settings-page.tsx
web/src/pages/create/creation-workspace-empty.tsx
web/src/pages/projects/project-overview.tsx
web/src/pages/projects/studio/script-view.tsx
web/src/pages/projects/studio/segment-dialog.tsx
web/src/pages/welcome/index.tsx
web/src/pages/welcome/story.ts
web/src/router.tsx
web/src/services/api/auth.ts
web/src/services/api/payments.ts
web/src/services/api/resources.ts
web/src/stores/use-appearance-store.ts
web/test/agent-chat-node-links.test.tsx
web/test/appearance-bootstrap.test.ts
web/test/browser/agent-chat-node-links.browser.tsx
web/test/canvas-audio-waveform.test.ts
web/test/canvas-layout-categories.test.ts
web/test/creation-task-recovery.test.ts
web/test/fixtures/canvas-script-editor.harness.tsx
web/test/fixtures/channel-model-templates.harness.tsx
web/test/generation-task-asset-recovery.test.ts
web/test/media-delivery-extension.test.ts
web/test/media-probe.test.ts
web/test/module-preload.test.ts
web/test/payment-brand-render.test.tsx
web/test/preload-locale.ts
web/test/provider-neutral-generation-effects.test.ts
web/test/run-browser-suite.ts
web/test/third-party-mcp-extension.test.ts
web/test/video-provider-newapi-limits.test.ts
web/test/welcome-contributors.test.ts
""".split())


def git(root, *args, check=True):
    result = subprocess.run(['git', '-C', str(root), *args], capture_output=True)
    if check and result.returncode:
        raise RuntimeError('git operation failed: ' + args[0])
    return result


def path_in(root, name):
    path = PurePosixPath(name)
    if path.is_absolute() or '..' in path.parts or '\\' in name or ':' in name:
        raise ValueError('invalid relative source path')
    target = root / name
    target.resolve().relative_to(root.resolve())
    return target


def text(path):
    return path.read_text(encoding='utf-8') if path.is_file() else None


def digest(value):
    return hashlib.sha256(value.encode()).hexdigest() if value is not None else None


def scoped(name):
    if name in HOST_FILES:
        return True
    path = PurePosixPath(name)
    return (name.startswith(SOURCE_DIRS) and path.suffix in SOURCE_SUFFIXES and
            not any(part.startswith('.') or part in {'node_modules', 'data', 'private'} for part in path.parts))


def make_patch(name, before, after):
    lines = ['diff --git a/' + name + ' b/' + name + '\n']
    if before is None:
        lines.append('new file mode 100644\n')
    elif after is None:
        lines.append('deleted file mode 100644\n')
    diff = difflib.unified_diff((before or '').splitlines(True), (after or '').splitlines(True),
                               fromfile='a/' + name if before is not None else '/dev/null',
                               tofile='b/' + name if after is not None else '/dev/null')
    for line in diff:
        lines.append(line if line.endswith('\n') else line + '\n\\ No newline at end of file\n')
    return ''.join(lines)


def save(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open('w', encoding='utf-8', newline='\n') as output:
        output.write(value)


def snapshot(root, output, baseline_ref='HEAD'):
    if output.exists():
        raise ValueError('snapshot already exists; choose a new directory')
    baseline_commit = git(root, 'rev-parse', '--verify', baseline_ref + '^{commit}').stdout.decode().strip()
    names = set(git(root, 'diff', '--no-renames', baseline_commit, '--name-only', '-z').stdout.decode().split('\0'))
    names.update(git(root, 'ls-files', '--others', '--exclude-standard', '-z').stdout.decode().split('\0'))
    files, patches = [], []
    for name in sorted(name for name in names if name and scoped(name)):
        raw = git(root, 'show', baseline_commit + ':' + name, check=False)
        before = raw.stdout.decode('utf-8').replace('\r\n', '\n') if raw.returncode == 0 else None
        after = text(path_in(root, name))
        if before == after:
            continue
        patch = make_patch(name, before, after)
        entry = {'path': name, 'baselineSHA256': digest(before), 'customSHA256': digest(after), 'patchSHA256': digest(patch)}
        files.append(entry)
        patches.append(patch)
        if before is not None:
            save(path_in(output / 'baseline', name), before)
        if after is not None:
            save(path_in(output / 'current', name), after)
        save(path_in(output / 'patches', name + '.patch'), patch)
    manifest = {'format': SNAPSHOT_FORMAT, 'upstreamCommit': baseline_commit,
                'createdAt': datetime.datetime.now(datetime.timezone.utc).isoformat(), 'files': files,
                'scope': 'Payment, protocol and R2 source and their reviewed host files. Binary packages are excluded.'}
    save(output / 'manifest.json', json.dumps(manifest, ensure_ascii=False, indent=2) + '\n')
    save(output / 'customizations.patch', ''.join(patches))
    print(json.dumps({'snapshot': str(output), 'files': len(files)}))


def state(root, entry):
    current = digest(text(path_in(root, entry['path'])))
    if current == entry['customSHA256']:
        return 'PRESERVED'
    if current is None:
        return 'MISSING'
    if current == entry['baselineSHA256']:
        return 'OVERWRITTEN'
    return 'REVIEW'


def load_snapshot(snapshot_path):
    manifest = json.loads((snapshot_path / 'manifest.json').read_text(encoding='utf-8'))
    if type(manifest.get('format')) is not int or manifest['format'] != SNAPSHOT_FORMAT:
        raise ValueError('unsupported snapshot format; create a new snapshot from the cleaned source tree')
    for entry in manifest['files']:
        name = entry['path']
        if not scoped(name):
            raise ValueError('path outside retained customizations: ' + name)
        before = text(path_in(snapshot_path / 'baseline', name))
        after = text(path_in(snapshot_path / 'current', name))
        if digest(before) != entry['baselineSHA256'] or digest(after) != entry['customSHA256']:
            raise ValueError('snapshot content hash mismatch: ' + name)
        patch = text(path_in(snapshot_path / 'patches', name + '.patch'))
        if digest(patch) != entry['patchSHA256'] or patch != make_patch(name, before, after):
            raise ValueError('snapshot patch mismatch: ' + name)
    return manifest


def check(root, snapshot_path, output):
    manifest = load_snapshot(snapshot_path)
    rows = [{'path': entry['path'], 'status': state(root, entry)} for entry in manifest['files']]
    result = {'files': rows, 'counts': dict(collections.Counter(row['status'] for row in rows)),
              'passed': all(row['status'] == 'PRESERVED' for row in rows),
              'note': 'REVIEW requires diff and feature tests; hashes alone cannot prove a feature is lost or retained.'}
    if output:
        save(output, json.dumps(result, ensure_ascii=False, indent=2) + '\n')
    print(json.dumps({'counts': result['counts'], 'passed': result['passed'], 'report': str(output) if output else None}))
    if not output:
        for row in rows:
            if row['status'] != 'PRESERVED':
                print(row['status'] + ' ' + row['path'])
    return 0 if result['passed'] else 2


def restore(root, snapshot_path, files_from, apply):
    manifest = load_snapshot(snapshot_path)
    selected = set(files_from.read_text(encoding='utf-8-sig').splitlines()) - {''}
    entries = {entry['path']: entry for entry in manifest['files']}
    if not selected or selected - entries.keys():
        raise ValueError('select at least one path from this snapshot')
    patches = []
    for name in sorted(selected):
        entry = entries[name]
        status = state(root, entry)
        if status == 'PRESERVED':
            continue
        if status == 'REVIEW':
            raise ValueError('upstream or local edits require manual merge: ' + name)
        patches.append(text(path_in(snapshot_path / 'patches', name + '.patch')))
    if not patches:
        print(json.dumps({'restored': 0, 'alreadyPreserved': len(selected)}))
        return
    patch = ''.join(patches).encode()
    # State checks already require the exact normalized baseline. Ignore only
    # context whitespace here so LF snapshots also restore Windows CRLF files.
    cmd = ['git', '-C', str(root), '-c', 'core.autocrlf=false', 'apply', '--ignore-space-change', '--whitespace=nowarn']
    result = subprocess.run(cmd + ['--check', '-'], input=patch, capture_output=True)
    if result.returncode:
        raise ValueError('patch check failed; no source changed; merge by symbols in the handbook')
    if apply:
        result = subprocess.run(cmd + ['-'], input=patch, capture_output=True)
        if result.returncode:
            raise RuntimeError('patch application failed')
    print(json.dumps({'patches': len(patches), 'applied': apply, 'dryRun': not apply}))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=['snapshot', 'check', 'restore'])
    parser.add_argument('--root', type=Path, default=Path(__file__).resolve().parents[2])
    parser.add_argument('--snapshot', type=Path)
    parser.add_argument('--output', type=Path)
    parser.add_argument('--files-from', type=Path)
    parser.add_argument('--apply', action='store_true', help='Actually apply selected patches; default is check only')
    parser.add_argument('--baseline-ref', default='HEAD', help='Official release commit, not a commit already containing customizations')
    args = parser.parse_args()
    root = args.root.resolve(strict=True)
    try:
        if args.action == 'snapshot':
            if args.output is None:
                parser.error('snapshot requires --output')
            snapshot(root, args.output.resolve(), args.baseline_ref)
        else:
            if args.snapshot is None:
                parser.error('check/restore requires --snapshot')
            saved = args.snapshot.resolve(strict=True)
            if args.action == 'check':
                return check(root, saved, args.output)
            if args.files_from is None:
                parser.error('restore requires --files-from')
            restore(root, saved, args.files_from, args.apply)
        return 0
    except (ValueError, RuntimeError, UnicodeError) as error:
        parser.exit(1, str(error) + '\n')


if __name__ == '__main__':
    raise SystemExit(main())
