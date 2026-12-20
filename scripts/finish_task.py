import argparse
import sys
from dataclasses import dataclass
from pathlib import Path

from sync_source import inspect_source


@dataclass(frozen=True)
class TaskSnapshot:
    files: int
    total_bytes: int
    strays: tuple[str, ...]


def finish_task(source, message):
    if not message.strip():
        raise ValueError('请填写本次完成的变更说明')
    report = inspect_source(source)
    return TaskSnapshot(files=report.files, total_bytes=report.total_bytes, strays=report.strays)


def main():
    source = Path(__file__).resolve().parents[1]
    parser = argparse.ArgumentParser(
        description='校验源码目录的完整性并记录本次变更说明，不执行任何 Git 操作。'
    )
    parser.add_argument('--message', required=True, help='本次实际完成的变更')
    options = parser.parse_args()
    try:
        result = finish_task(source, options.message)
    except (OSError, ValueError) as error:
        print(str(error), file=sys.stderr)
        return 1
    print(f'源码完整：{result.files} 个文件，{result.total_bytes / 1024:.1f} KB')
    print('源码目录：' + str(source))
    if result.strays:
        print('残留构建产物：')
        for name in result.strays[:20]:
            print('  ' + name)
        return 1
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
