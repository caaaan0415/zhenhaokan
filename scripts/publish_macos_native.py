import argparse
import json
import subprocess
import sys
import urllib.request
from pathlib import Path

root = Path(__file__).resolve().parents[1]
output = root / 'dist' / 'macos-native'
manifest_name = 'native-mac.json'
remote_directory = '/var/www/zhenhaokan/'
manifest_url = 'https://us.csqapp.xyz/zhenhaokan/native-mac.json'


def main():
    parser = argparse.ArgumentParser(description='把 macOS 原生版的安装包和更新清单上传到更新服务器')
    parser.add_argument('--host', default='us', help='~/.ssh/config 里的主机别名')
    parser.add_argument('--remote-directory', default=remote_directory)
    parser.add_argument('--skip-verify', action='store_true', help='上传后不校验线上清单')
    options = parser.parse_args()

    manifest_file = output / manifest_name
    if not manifest_file.is_file():
        raise SystemExit('缺少更新清单，请先运行 scripts/package_macos_native.py。')
    manifest = json.loads(manifest_file.read_text(encoding='utf-8'))
    dmg_name = Path(manifest['macos']['url']).name
    dmg = output / dmg_name
    if not dmg.is_file():
        raise SystemExit('缺少安装包：' + str(dmg))

    destination = f'{options.host}:{options.remote_directory}'
    print(f'+ scp {dmg.name} {manifest_name} {destination}', flush=True)
    subprocess.run(['scp', '-o', 'BatchMode=yes', str(dmg), str(manifest_file), destination], check=True)

    if options.skip_verify:
        return
    with urllib.request.urlopen(manifest_url, timeout=30) as response:
        remote = json.loads(response.read().decode('utf-8'))
    if remote.get('build') != manifest.get('build') or remote.get('macos', {}).get('sha256') != manifest['macos']['sha256']:
        raise SystemExit('线上清单与本地不一致，请检查上传结果。')
    print('已上传并确认线上清单构建号为 ' + str(remote['build']))


if __name__ == '__main__':
    try:
        main()
    except subprocess.CalledProcessError as error:
        print('上传失败：' + ' '.join(str(value) for value in error.cmd), file=sys.stderr)
        sys.exit(error.returncode or 1)
