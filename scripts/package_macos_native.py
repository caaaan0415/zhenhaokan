import argparse
import hashlib
import json
import platform
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

root = Path(__file__).resolve().parents[1]
project_dir = root / 'macos_native'
manifest_name = 'native-mac.json'
download_base = 'https://us.csqapp.xyz/zhenhaokan/'


def run(arguments, **kwargs):
    print('+ ' + ' '.join(str(value) for value in arguments), flush=True)
    subprocess.run(arguments, check=True, **kwargs)


def read_setting(name, default):
    for line in (project_dir / 'project.yml').read_text(encoding='utf-8').splitlines():
        stripped = line.strip()
        if stripped.startswith(name + ':'):
            return stripped.split(':', 1)[1].strip().strip('"')
    return default


def sha256(path):
    digest = hashlib.sha256()
    with path.open('rb') as stream:
        for chunk in iter(lambda: stream.read(1 << 20), b''):
            digest.update(chunk)
    return digest.hexdigest()


def main():
    parser = argparse.ArgumentParser(description='打包真好看 macOS 原生版并生成更新清单')
    parser.add_argument('--notes', default='', help='更新说明')
    parser.add_argument('--min-build', type=int, default=0, help='低于这个构建号必须更新')
    parser.add_argument('--no-build', action='store_true', help='复用已有 Release 产物')
    options = parser.parse_args()

    version = read_setting('MARKETING_VERSION', '1.0.0')
    build = read_setting('CURRENT_PROJECT_VERSION', '1')
    if not build.isdigit():
        raise SystemExit('CURRENT_PROJECT_VERSION 必须是数字。')
    if not options.no_build:
        run([sys.executable, str(root / 'scripts' / 'build_macos_native.py'),
             '--configuration', 'Release'])
    products = root / 'work' / 'macos-native' / 'DerivedData' / 'Build' / 'Products' / 'Release'
    apps = sorted(path for path in products.glob('*.app') if path.is_dir())
    if not apps:
        raise SystemExit('缺少 macOS Release 产物：' + str(products))
    app = apps[0]
    if not (app / 'Contents' / 'Resources' / 'ZhenHaokanUpdater.app' / 'Contents' / 'MacOS' / 'ZhenHaokanUpdater').is_file():
        raise SystemExit('应用里没有更新助手，请重新构建。')

    output = root / 'dist' / 'macos-native'
    output.mkdir(parents=True, exist_ok=True)
    architecture = 'arm64' if platform.machine() == 'arm64' else 'x64'
    dmg = output / f'zhenhaokan-native-{version}+{build}-macos-{architecture}.dmg'

    staging = Path(tempfile.mkdtemp(prefix='zhenhaokan-native-dmg-'))
    try:
        staged = staging / app.name
        run(['ditto', str(app), str(staged)])
        (staging / 'Applications').symlink_to('/Applications')
        if dmg.exists():
            dmg.unlink()
        run(['hdiutil', 'create', '-volname', '真好看', '-srcfolder', str(staging),
             '-ov', '-format', 'UDZO', str(dmg)])
    finally:
        shutil.rmtree(staging)

    digest = sha256(dmg)
    manifest = {
        'version': version,
        'build': int(build),
        'notes': options.notes,
        'min_build': options.min_build,
        'macos': {
            'url': download_base + dmg.name,
            'sha256': digest,
        },
    }
    (output / manifest_name).write_text(
        json.dumps(manifest, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    (output / 'SHA256SUMS.txt').write_text(f'{digest}  {dmg.name}\n', encoding='ascii')
    print('安装包：' + str(dmg))
    print('更新清单：' + str(output / manifest_name))


if __name__ == '__main__':
    main()
