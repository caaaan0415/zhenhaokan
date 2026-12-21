import argparse
import hashlib
import json
import plistlib
import subprocess
import sys
import urllib.request
from pathlib import Path

root = Path(__file__).resolve().parents[1]
output = root / 'dist' / 'ios-native'
manifest_name = 'native-ios.json'
ota_name = 'native-ios.plist'
remote_directory = '/var/www/zhenhaokan/'
manifest_url = 'https://us.csqapp.xyz/zhenhaokan/native-ios.json'
download_base = 'https://us.csqapp.xyz/zhenhaokan/'


def read_setting(name, default):
    for line in (root / 'ios_native' / 'project.yml').read_text(encoding='utf-8').splitlines():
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
    parser = argparse.ArgumentParser(description='把真好看 iOS 原生版 ipa 与 OTA manifest 上传到更新服务器')
    parser.add_argument('--host', default='us', help='~/.ssh/config 里的主机别名')
    parser.add_argument('--remote-directory', default=remote_directory)
    parser.add_argument('--notes', default='', help='更新说明')
    parser.add_argument('--skip-verify', action='store_true', help='上传后不校验线上清单')
    options = parser.parse_args()

    version = read_setting('MARKETING_VERSION', '0')
    build = read_setting('CURRENT_PROJECT_VERSION', '0')
    bundle_identifier = read_setting('PRODUCT_BUNDLE_IDENTIFIER', 'com.chenshengquan.zhenhaokan')
    ipa = output / f'zhenhaokan-native-{version}+{build}-ios.ipa'
    if not ipa.is_file():
        raise SystemExit('缺少 ipa：请先运行 scripts/build_ios_native.py --ipa。')

    url = download_base + ipa.name
    # 文件名里的 + 在某些下载器里会被当空格解；%2B 编码对三种客户端行为都安全。
    remote_url = url.replace('+', '%2B')
    digest = sha256(ipa)
    manifest = {
        'version': version,
        'build': int(build),
        'notes': options.notes,
        'min_build': 0,
        'ios': {'url': remote_url, 'sha256': digest},
    }
    (output / manifest_name).write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    ota_manifest = {
        'items': [{
            'assets': [{'kind': 'software-package', 'url': remote_url}],
            'metadata': {
                'bundle-identifier': bundle_identifier,
                'bundle-version': str(build),
                'kind': 'software',
                'title': '真好看',
            },
        }]
    }
    (output / ota_name).write_bytes(plistlib.dumps(ota_manifest))

    destination = f'{options.host}:{options.remote_directory}'
    names = [ipa.name, ota_name, manifest_name]
    print(f'+ scp {" ".join(names)} {destination}', flush=True)
    subprocess.run(['scp', '-o', 'BatchMode=yes', str(ipa), str(output / ota_name),
                    str(output / manifest_name), destination], check=True)
    subprocess.run(['ssh', '-o', 'BatchMode=yes', options.host,
                    'chmod 644 ' + ' '.join(remote_directory + name for name in names)], check=True)

    if options.skip_verify:
        return
    with urllib.request.urlopen(manifest_url, timeout=30) as response:
        remote = json.loads(response.read().decode('utf-8'))
    if remote.get('build') != manifest['build'] or remote.get('ios', {}).get('sha256') != digest:
        raise SystemExit('线上清单与本地不一致，请检查上传结果。')
    print(f'已上传并确认线上清单构建号为 {remote["build"]}：{url}、{ota_name}、{manifest_name}')


if __name__ == '__main__':
    try:
        main()
    except subprocess.CalledProcessError as error:
        print('上传失败：' + ' '.join(str(value) for value in error.cmd), file=sys.stderr)
        sys.exit(error.returncode or 1)