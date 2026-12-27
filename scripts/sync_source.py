import argparse
import fnmatch
import os
import sys
from dataclasses import dataclass
from pathlib import Path


SOURCE_DIRECTORIES = {
    'native', 'scripts', 'ios_native', 'macos_native',
}
SOURCE_FILES = {
    '.gitattributes', '.gitignore', 'AGENTS.md', 'README.md', 'PROJECT.md', 'LICENSE',
}
EXCLUDED_DIRECTORIES = {
    '.git', '.build', 'build', 'dist', '.work', 'DerivedData', 'Frameworks', 'Helpers',
    '__pycache__', '.pytest_cache', '.DS_Store', 'xcuserdata', 'Pods', '.swiftpm',
}
EXCLUDED_NAMES = {
    '.DS_Store', 'Thumbs.db', 'local.properties', 'key.properties',
}
EXCLUDED_PATTERNS = (
    '*.log', '*.pyc', '*.pyo', '*.class', '*.jar', '*.aar', '*.dll', '*.so', '*.dylib',
    '*.a', '*.o', '*.obj', '*.apk', '*.aab', '*.ipa', '*.exe', '*.zip', '*.7z', '*.tar',
    '*.gz', '*.tgz', '*.jks', '*.keystore', '*.p12', '*.pfx', '*.pem', '*.key', '*.suo',
    '*.user', '*.userosscache', '*.sln.docstates', '*.xcframework', '*.framework', '*.app',
    '*.dmg', '*.xcuserstate', '._*',
)
EXCLUDED_PATHS = {
    'ios/DuanjuCore',
    'native/build',
    'macos_native/Frameworks',
    'macos_native/ZhenHaokanMac/Updater',
}
SOURCE_ASSETS = {
    'native/core/hongguo_f13_blob.gz',
}
REQUIRED_FILES = {
    'AGENTS.md', 'README.md', 'PROJECT.md', 'LICENSE',
    'native/go.mod', 'native/go.sum', 'native/bridge/main.go', 'native/cmd/macos_updater/main.go',
    'native/modulecore/module_loader.go',
    'native/modulecore/bundled/huangguoai/manifest.json',
    'native/modulecore/bundled/huangju/manifest.json',
    'native/modulecore/bundled/jinguoduanju/manifest.json',
    'scripts/build_ios.py', 'scripts/build_ios_native.py', 'scripts/build_macos_native.py',
    'scripts/package_macos_native.py', 'scripts/publish_macos_native.py', 'scripts/finish_task.py',
    'scripts/hg-playback.json', 'scripts/publish_ios_native.py', 'scripts/build_download_page.py',
    'scripts/download_api_server.py', 'scripts/deploy_download_api.py',
    'ios_native/project.yml', 'ios_native/ZhenHaokan/App/ZhenHaokanApp.swift',
    'ios_native/ZhenHaokanUITests/DanmakuLaunchUITests.swift',
    'macos_native/project.yml', 'macos_native/ZhenHaokanMac/Info.plist',
}


@dataclass(frozen=True)
class SourceReport:
    files: int
    total_bytes: int
    strays: tuple[str, ...]

    @property
    def changed(self):
        return bool(self.strays)


def excluded(relative):
    if any(part in EXCLUDED_DIRECTORIES for part in relative.parts):
        return True
    name = relative.name
    if name in EXCLUDED_NAMES or relative.as_posix() in EXCLUDED_PATHS:
        return True
    if name.startswith('.env') and name not in {'.env.example', '.env.sample', '.env.template'}:
        return True
    if any(fnmatch.fnmatchcase(part.lower(), pattern) for part in relative.parts for pattern in EXCLUDED_PATTERNS):
        return True
    if relative.parts[:2] in {('windows', 'x64'), ('windows', 'x86')}:
        return True
    return False


def source_files(source):
    selected = {}
    for directory, folders, files in os.walk(source, followlinks=False):
        base = Path(directory)
        folders[:] = sorted(
            name for name in folders
            if not (base / name).is_symlink()
            and not excluded((base / name).relative_to(source))
            and (base != source or name in SOURCE_DIRECTORIES)
        )
        for name in sorted(files):
            path = base / name
            relative = path.relative_to(source)
            if path.is_symlink() or not path.is_file() or excluded(relative):
                continue
            if base == source and name not in SOURCE_FILES and not any(
                fnmatch.fnmatchcase(name, pattern)
                for pattern in ('LICENSE', 'LICENSE.*', 'COPYING', 'COPYING.*', 'NOTICE', 'NOTICE.*')
            ):
                continue
            selected[relative] = path
    missing = REQUIRED_FILES - {path.as_posix() for path in selected}
    if missing:
        raise ValueError('源码缺少必要文件：' + ', '.join(sorted(missing)))
    return selected


def stray_artifacts(source):
    strays = []
    for directory, folders, files in os.walk(source, followlinks=False):
        base = Path(directory)
        if base == source:
            folders[:] = sorted(name for name in folders if name in SOURCE_DIRECTORIES)
        else:
            kept = []
            for name in sorted(folders):
                relative = (base / name).relative_to(source)
                if name in EXCLUDED_DIRECTORIES or relative.as_posix() in EXCLUDED_PATHS:
                    continue
                if any(fnmatch.fnmatchcase(part.lower(), pattern) for part in relative.parts for pattern in EXCLUDED_PATTERNS):
                    strays.append(relative.as_posix())
                    continue
                kept.append(name)
            folders[:] = kept
        for name in sorted(files):
            path = base / name
            if path.is_symlink() or not path.is_file():
                continue
            relative = path.relative_to(source)
            if relative.as_posix() in EXCLUDED_PATHS or relative.as_posix() in SOURCE_ASSETS:
                continue
            if base == source and name not in SOURCE_FILES:
                continue
            if any(fnmatch.fnmatchcase(part.lower(), pattern) for part in relative.parts for pattern in EXCLUDED_PATTERNS):
                strays.append(relative.as_posix())
    return tuple(sorted(strays))


def inspect_source(source):
    selected = source_files(source)
    return SourceReport(
        files=len(selected),
        total_bytes=sum(path.stat().st_size for path in selected.values()),
        strays=stray_artifacts(source),
    )


def main():
    source = Path(__file__).resolve().parents[1]
    parser = argparse.ArgumentParser(
        description='校验单一源码目录的完整性：必要文件齐备，且没有残留构建产物。不执行任何 Git 操作。'
    )
    parser.add_argument('--check', action='store_true', help='只检查，不修改文件')
    options = parser.parse_args()
    try:
        report = inspect_source(source)
    except (OSError, ValueError) as error:
        print(str(error), file=sys.stderr)
        return 2
    print(f'源码完整：{report.files} 个文件，{report.total_bytes / 1024:.1f} KB。')
    print('源码目录：' + str(source))
    if report.strays:
        print('残留构建产物：')
        for name in report.strays[:20]:
            print('  ' + name)
        return 1
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
