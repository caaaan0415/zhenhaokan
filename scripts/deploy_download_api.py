#!/usr/bin/env python3
import argparse
import subprocess
import sys
from pathlib import Path

REPO = Path(__file__).resolve().parents[1]
SERVER_SOURCE = REPO / 'scripts' / 'download_api_server.py'
REMOTE_DIR = '/opt/zhenhaokan-download-api'
UNIT_NAME = 'zhenhaokan-download-api.service'
UNIT = f"""[Unit]
Description=Zhenhaokan download API (delete packages under /var/www/zhenhaokan)
After=network.target

[Service]
ExecStart=/usr/bin/python3 {REMOTE_DIR}/server.py
Restart=on-failure

[Install]
WantedBy=multi-user.target
"""


def remote(host, command, stdin=None):
    result = subprocess.run(
        ['ssh', '-o', 'BatchMode=yes', host, command],
        input=stdin, capture_output=True, text=True,
    )
    if result.returncode != 0:
        raise RuntimeError(result.stderr.strip() or f'ssh {host} 失败：{command}')
    return result.stdout


def main():
    parser = argparse.ArgumentParser(description='部署下载页删除 API：上传 server.py、装 systemd 单元并重启。')
    parser.add_argument('--host', default='us', help='~/.ssh/config 里的主机别名')
    options = parser.parse_args()
    try:
        remote(options.host, f'mkdir -p {REMOTE_DIR}')
        subprocess.run(
            ['scp', '-o', 'BatchMode=yes', str(SERVER_SOURCE), f'{options.host}:{REMOTE_DIR}/server.py'],
            check=True, capture_output=True,
        )
        remote(options.host, f'cat > /etc/systemd/system/{UNIT_NAME}', stdin=UNIT)
        remote(options.host, 'systemctl daemon-reload')
        remote(options.host, f'systemctl enable {UNIT_NAME} && systemctl restart {UNIT_NAME}')
        remote(options.host, f'systemctl is-active {UNIT_NAME}')
        remote(options.host, 'sleep 1')
        health = remote(options.host, 'curl -s http://127.0.0.1:8090/health')
        page_code = remote(options.host, "curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8090/")
        if page_code.strip() != '200':
            raise RuntimeError(f'下载页返回 {page_code.strip()}，预期 200')
    except (RuntimeError, OSError, subprocess.CalledProcessError) as error:
        print(str(error), file=sys.stderr)
        return 2
    print(f'下载 API 已部署：{REMOTE_DIR}/server.py（{UNIT_NAME}），健康检查 {health.strip()}，下载页 {page_code.strip()}')
    return 0


if __name__ == '__main__':
    raise SystemExit(main())