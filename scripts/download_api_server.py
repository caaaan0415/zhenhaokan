#!/usr/bin/env python3
import html
import json
import os
import re
import urllib.parse
from datetime import datetime
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlparse

ROOT = '/var/www/zhenhaokan/'
PORT = 8090
BASE_URL = 'https://us.csqapp.xyz/zhenhaokan/'
IOS_PATTERN = re.compile(r'^zhenhaokan-native-(\d+\.\d+\.\d+)\+(\d+)-ios\.ipa$')
MAC_PATTERN = re.compile(r'^zhenhaokan-native-(\d+\.\d+\.\d+)\+(\d+)-macos-arm64\.dmg$')
NAME_PATTERN = re.compile(r'^zhenhaokan-native-\d+\.\d+\.\d+\+\d+-(?:ios\.ipa|macos-arm64\.dmg)$')


def sort_key(entry):
    match = IOS_PATTERN.match(entry['name']) or MAC_PATTERN.match(entry['name'])
    version, build = match.group(1), int(match.group(2))
    return (tuple(int(part) for part in version.split('.')), build)


def human_size(size):
    if size >= 1048576:
        return f'{size / 1048576:.1f} MB'
    return f'{size / 1024:.0f} KB'


def file_rows(entries, current_version, current_build):
    rows = []
    for entry in sorted(entries, key=sort_key, reverse=True):
        match = IOS_PATTERN.match(entry['name']) or MAC_PATTERN.match(entry['name'])
        version, build = match.group(1), int(match.group(2))
        href = urllib.parse.quote(entry['name'])
        badge = ' <span class="badge">当前</span>' if version == current_version and build == current_build else ''
        rows.append(
            '<tr>'
            f'<td><a class="file" href="{href}">{html.escape(entry["name"])}</a>{badge}</td>'
            f'<td>{version}（{build}）</td>'
            f'<td>{human_size(entry["size"])}</td>'
            f'<td>{html.escape(entry["date"])}</td>'
            f'<td><a class="download" href="{href}">下载</a></td>'
            f'<td><button class="del" data-name="{html.escape(entry["name"], quote=True)}">删除</button></td>'
            '</tr>'
        )
    return '\n'.join(rows)


def current_card(platform, manifest, href, sha256):
    if not manifest:
        return (
            f'<div class="card"><div class="card-title">{platform}</div>'
            '<div class="card-notes">线上清单读取失败</div></div>'
        )
    return (
        f'<div class="card"><div class="card-title">{platform}</div>'
        f'<div class="card-version">{html.escape(manifest["version"])}（构建号 {manifest["build"]}）</div>'
        f'<div class="card-notes">{html.escape(manifest.get("notes") or "")}</div>'
        f'<a class="download big" href="{href}">下载 {platform} 安装包</a>'
        f'<div class="card-sha">SHA256 {html.escape(sha256)}</div></div>'
    )


def render_page(entries, ios_manifest, mac_manifest, generated):
    ios_entries = [entry for entry in entries if IOS_PATTERN.match(entry['name'])]
    mac_entries = [entry for entry in entries if MAC_PATTERN.match(entry['name'])]
    ios_current = ios_manifest['ios']['url'] if ios_manifest else ''
    mac_current = mac_manifest['macos']['url'] if mac_manifest else ''
    ios_sha = ios_manifest['ios']['sha256'] if ios_manifest else ''
    mac_sha = mac_manifest['macos']['sha256'] if mac_manifest else ''
    return f"""<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>真好看 · 下载</title>
<style>
:root {{ color-scheme: dark; }}
body {{ margin: 0; background: #0B0B0D; color: rgba(255,255,255,0.94);
  font: 15px/1.6 -apple-system, "PingFang SC", "Helvetica Neue", sans-serif; }}
main {{ max-width: 860px; margin: 0 auto; padding: 40px 20px 64px; }}
h1 {{ font-size: 24px; margin: 0 0 4px; }}
.subtitle {{ color: rgba(255,255,255,0.62); font-size: 13px; margin-bottom: 28px; }}
.cards {{ display: flex; gap: 16px; flex-wrap: wrap; margin-bottom: 36px; }}
.card {{ flex: 1 1 320px; background: #141417; border: 1px solid rgba(255,255,255,0.10);
  border-radius: 16px; padding: 18px 20px; }}
.card-title {{ color: #F5A524; font-weight: 700; font-size: 13px; letter-spacing: 0.04em; }}
.card-version {{ font-size: 20px; font-weight: 700; margin: 6px 0 4px; }}
.card-notes {{ color: rgba(255,255,255,0.62); font-size: 13px; min-height: 20px; }}
.card-sha {{ color: rgba(255,255,255,0.38); font-size: 11px; margin-top: 10px;
  word-break: break-all; font-family: ui-monospace, monospace; }}
a.download {{ display: inline-block; background: #F5A524; color: #0B0B0D; font-weight: 700;
  text-decoration: none; border-radius: 999px; padding: 6px 16px; font-size: 13px; }}
a.download.big {{ margin-top: 12px; padding: 9px 20px; font-size: 14px; }}
button.del {{ background: transparent; color: rgba(255,255,255,0.62);
  border: 1px solid rgba(255,255,255,0.18); border-radius: 999px;
  padding: 4px 12px; font-size: 12px; cursor: pointer; }}
button.del:hover {{ color: #F5A524; border-color: #F5A524; }}
button.del:disabled {{ opacity: 0.4; cursor: default; }}
h2 {{ font-size: 16px; margin: 32px 0 10px; }}
table {{ width: 100%; border-collapse: collapse; font-size: 13px; }}
th, td {{ text-align: left; padding: 8px 10px; border-bottom: 1px solid rgba(255,255,255,0.08);
  white-space: nowrap; }}
th {{ color: rgba(255,255,255,0.62); font-weight: 600; font-size: 12px; }}
td a.file {{ color: rgba(255,255,255,0.94); text-decoration: none;
  font-family: ui-monospace, monospace; font-size: 12px; }}
td a.file:hover {{ color: #F5A524; }}
.badge {{ background: rgba(245,165,36,0.18); color: #F5A524; border-radius: 999px;
  padding: 2px 8px; font-size: 11px; font-weight: 700; }}
footer {{ color: rgba(255,255,255,0.38); font-size: 12px; margin-top: 40px; }}
</style>
</head>
<body>
<main>
<h1>真好看 · 下载</h1>
<div class="subtitle">开发下载列表 · 生成于 {generated} · 数据来自 {BASE_URL} 目录与线上清单</div>
<div class="cards">
{current_card('iOS / iPadOS', ios_manifest, ios_current, ios_sha)}
{current_card('macOS', mac_manifest, mac_current, mac_sha)}
</div>
<h2>iOS 安装包（.ipa）</h2>
<table>
<thead><tr><th>文件</th><th>版本（构建号）</th><th>大小</th><th>上传时间</th><th></th><th>操作</th></tr></thead>
<tbody>
{file_rows(ios_entries, ios_manifest['version'] if ios_manifest else '', ios_manifest['build'] if ios_manifest else -1)}
</tbody>
</table>
<h2>macOS 安装包（.dmg，Apple Silicon）</h2>
<table>
<thead><tr><th>文件</th><th>版本（构建号）</th><th>大小</th><th>上传时间</th><th></th><th>操作</th></tr></thead>
<tbody>
{file_rows(mac_entries, mac_manifest['version'] if mac_manifest else '', mac_manifest['build'] if mac_manifest else -1)}
</tbody>
</table>
<footer>iOS 手动安装（数据线 / Finder / AltStore）覆盖即可；macOS 打开 DMG 拖入「应用程序」。构建号以线上清单 native-ios.json / native-mac.json 为准。「删除」只移除服务器上的安装包文件，不改清单。</footer>
</main>
<script>
document.querySelectorAll('button.del').forEach(function (btn) {{
  btn.addEventListener('click', function () {{
    var name = btn.dataset.name;
    if (!confirm('删除 ' + name + ' ？')) return;
    btn.disabled = true;
    fetch('_api/delete?name=' + encodeURIComponent(name), {{ method: 'POST' }})
      .then(function (response) {{ return response.json(); }})
      .then(function () {{ location.reload(); }})
      .catch(function () {{ btn.disabled = false; }});
  }});
}});
</script>
</body>
</html>
"""


def local_entries():
    entries = []
    for name in os.listdir(ROOT):
        path = os.path.join(ROOT, name)
        if not os.path.isfile(path):
            continue
        stat = os.stat(path)
        entries.append({
            'name': name,
            'size': stat.st_size,
            'date': datetime.fromtimestamp(stat.st_mtime).strftime('%Y-%m-%d %H:%M'),
        })
    return entries


def local_manifest(name):
    try:
        with open(os.path.join(ROOT, name), encoding='utf-8') as handle:
            return json.load(handle)
    except (OSError, ValueError):
        return None


class DownloadApiHandler(BaseHTTPRequestHandler):
    def do_GET(self):
        path = urlparse(self.path).path
        if path == '/health':
            self._send(200, {'ok': True}, content_type='application/json')
        elif path in ('/', '/index'):
            page = render_page(
                local_entries(),
                local_manifest('native-ios.json'),
                local_manifest('native-mac.json'),
                datetime.now().strftime('%Y-%m-%d %H:%M'),
            ).encode('utf-8')
            self._send(200, page, content_type='text/html; charset=utf-8')
        else:
            self._send(404, {'ok': False, 'error': 'unknown path'}, content_type='application/json')

    def do_POST(self):
        parsed = urlparse(self.path)
        if parsed.path != '/delete':
            self._send(404, {'ok': False, 'error': 'unknown path'}, content_type='application/json')
            return
        name = parse_qs(parsed.query).get('name', [''])[0]
        if not NAME_PATTERN.match(name):
            self._send(400, {'ok': False, 'error': f'bad name: {name}'}, content_type='application/json')
            return
        path = os.path.join(ROOT, name)
        if not os.path.isfile(path):
            self._send(404, {'ok': False, 'error': 'file not found'}, content_type='application/json')
            return
        os.remove(path)
        self._send(200, {'ok': True, 'deleted': name}, content_type='application/json')

    def _send(self, code, payload, content_type='application/json'):
        body = payload if isinstance(payload, bytes) else json.dumps(payload).encode('utf-8')
        self.send_response(code)
        self.send_header('Content-Type', content_type)
        self.send_header('Content-Length', str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, fmt, *args):
        pass


if __name__ == '__main__':
    ThreadingHTTPServer(('127.0.0.1', PORT), DownloadApiHandler).serve_forever()