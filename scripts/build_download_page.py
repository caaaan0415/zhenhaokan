#!/usr/bin/env python3
import argparse
import json
import re
import subprocess
import sys
from datetime import datetime

from download_api_server import BASE_URL, render_page

REMOTE_DIR = '/var/www/zhenhaokan/'


def remote_run(host, command):
    result = subprocess.run(
        ['ssh', '-o', 'BatchMode=yes', host, command],
        capture_output=True, text=True,
    )
    if result.returncode != 0:
        raise RuntimeError(result.stderr.strip() or f'ssh {host} 失败：{command}')
    return result.stdout


def remote_entries(host):
    output = remote_run(host, f'ls -la --time-style=+%Y-%m-%d\\ %H:%M {REMOTE_DIR}')
    entries = []
    for line in output.splitlines():
        parts = line.split()
        if len(parts) < 8 or not parts[0].startswith('-'):
            continue
        entries.append({'name': parts[7], 'size': int(parts[4]), 'date': f'{parts[5]} {parts[6]}'})
    return entries


def remote_manifest(host, name):
    return json.loads(remote_run(host, f'cat {REMOTE_DIR}{name}'))


def main():
    parser = argparse.ArgumentParser(
        description='生成 /var/www/zhenhaokan/index.html 静态后备页并上传（页面平时由 download API 实时渲染）。'
    )
    parser.add_argument('--host', default='us', help='~/.ssh/config 里的主机别名')
    options = parser.parse_args()
    try:
        entries = remote_entries(options.host)
        ios_manifest = mac_manifest = None
        try:
            ios_manifest = remote_manifest(options.host, 'native-ios.json')
        except RuntimeError as error:
            print(f'警告：{error}', file=sys.stderr)
        try:
            mac_manifest = remote_manifest(options.host, 'native-mac.json')
        except RuntimeError as error:
            print(f'警告：{error}', file=sys.stderr)
        page = render_page(entries, ios_manifest, mac_manifest, datetime.now().strftime('%Y-%m-%d %H:%M'))
    except (RuntimeError, OSError, KeyError, ValueError) as error:
        print(str(error), file=sys.stderr)
        return 2
    process = subprocess.run(
        ['ssh', '-o', 'BatchMode=yes', options.host, f'cat > {REMOTE_DIR}index.html'],
        input=page, text=True,
    )
    if process.returncode != 0:
        print('上传 index.html 失败', file=sys.stderr)
        return 1
    print(f'已上传静态后备页：{BASE_URL}index.html（{len(page.encode("utf-8"))} 字节；实时页由 /zhenhaokan/ 直接渲染）')
    return 0


if __name__ == '__main__':
    raise SystemExit(main())