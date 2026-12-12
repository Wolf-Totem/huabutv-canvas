"""Build domestic/overseas Alipay adapters; never install or switch orders."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import zipfile

ROOT = Path(__file__).resolve().parents[2]


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--output', required=True)
    parser.add_argument('--variant', choices=['domestic', 'overseas'], default='domestic')
    args = parser.parse_args()
    output = Path(args.output).resolve()
    output.mkdir(parents=True, exist_ok=True)
    source = ROOT/'backend/extensions/payment-huifu'/('plugin-overseas' if args.variant == 'overseas' else 'plugin')
    manifest = json.loads((source/'manifest.json').read_text(encoding='utf-8'))
    targets = [('linux', 'amd64'), ('linux', 'arm64'), ('darwin', 'amd64'), ('darwin', 'arm64'), ('windows', 'amd64'), ('windows', 'arm64')]
    binaries = []
    for system, arch in targets:
        binary = output/('provider-'+system+'-'+arch+('.exe' if system == 'windows' else ''))
        env = dict(os.environ, GOOS=system, GOARCH=arch, CGO_ENABLED='0')
        command = './extensions/payment-huifu/cmd/overseas' if args.variant == 'overseas' else './extensions/payment-huifu/cmd'
        subprocess.run(['go', 'build', '-trimpath', '-ldflags=-s -w', '-o', str(binary), command], cwd=ROOT/'backend', env=env, check=True)
        binaries.append(binary)
    package = output/(manifest['id']+'.yingce-plugin')
    with zipfile.ZipFile(package, 'w', zipfile.ZIP_DEFLATED, strict_timestamps=False) as archive:
        for file in source.rglob('*'):
            if file.is_file(): archive.write(file, file.relative_to(source).as_posix())
        for binary in binaries: archive.write(binary, 'backend/'+binary.name)
    print(json.dumps({'package': str(package), 'sha256': hashlib.sha256(package.read_bytes()).hexdigest(), 'targets': len(targets)}))


if __name__ == '__main__':
    main()
