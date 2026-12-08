import argparse
import glob
import os
import shutil
import subprocess
import sys
from pathlib import Path

root = Path(__file__).resolve().parents[1]
project_dir = root / 'macos_native'
project_file = project_dir / 'ZhenHaokanMac.xcodeproj'
derived_data = root / 'work' / 'macos-native' / 'DerivedData'
bundle_id = 'com.chenshengquan.zhenhaokan.mac'

UPDATER_INFO = """<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
\t<key>CFBundleExecutable</key>
\t<string>ZhenHaokanUpdater</string>
\t<key>CFBundleIdentifier</key>
\t<string>com.chenshengquan.zhenhaokan.mac.updater</string>
\t<key>CFBundleName</key>
\t<string>真好看更新</string>
\t<key>CFBundlePackageType</key>
\t<string>APPL</string>
\t<key>CFBundleShortVersionString</key>
\t<string>1.0</string>
\t<key>CFBundleVersion</key>
\t<string>1</string>
\t<key>LSMinimumSystemVersion</key>
\t<string>15.0</string>
\t<key>LSUIElement</key>
\t<true/>
</dict>
</plist>
"""

FFMPEG_FRAMEWORKS = (
    'ffmpegkit', 'libavcodec', 'libavdevice', 'libavfilter',
    'libavformat', 'libavutil', 'libswresample', 'libswscale',
)


def run(arguments, **kwargs):
    print('+ ' + ' '.join(str(value) for value in arguments), flush=True)
    subprocess.run(arguments, check=True, **kwargs)


def ensure_tools():
    for tool in ('xcodebuild', 'xcodegen'):
        if not shutil.which(tool):
            raise SystemExit(f'缺少 {tool}。请安装完整 Xcode 和 XcodeGen。')


def prepare_ffmpeg_frameworks():
    destination = project_dir / 'Frameworks'
    destination.mkdir(exist_ok=True)
    missing = [name for name in FFMPEG_FRAMEWORKS
               if not (destination / f'{name}.framework').exists()]
    if not missing:
        return
    patterns = [
        str(Path.home() / '.pub-cache' / 'hosted' / '*' / 'ffmpeg_kit_flutter_new_min_gpl-*' / 'macos' / 'Frameworks'),
        str(root / 'macos' / 'Pods' / 'ffmpeg_kit_flutter_new_min_gpl' / 'Frameworks'),
    ]
    source = None
    for pattern in patterns:
        matches = sorted(glob.glob(pattern))
        if matches:
            source = Path(matches[-1])
            break
    if source is None:
        raise SystemExit('找不到 FFmpegKit macOS 依赖。请先运行 flutter pub get，让 Flutter 版依赖下载 FFmpegKit。')
    for name in missing:
        origin = source / f'{name}.framework'
        if not origin.exists():
            raise SystemExit(f'FFmpegKit 缺少 {name}.framework，请重新获取 Flutter 依赖。')
        link = destination / f'{name}.framework'
        if link.is_symlink() or link.exists():
            if link.is_symlink():
                link.unlink()
            else:
                shutil.rmtree(link)
        link.symlink_to(origin)
    print('已链接 FFmpegKit macOS 依赖：' + str(source), flush=True)


def build_core():
    go = shutil.which('go')
    if not go:
        raise SystemExit('请安装 Go。')
    environment = os.environ.copy()
    environment.setdefault('GOPROXY', 'https://goproxy.cn,direct')
    environment.setdefault('GOSUMDB', 'off')
    environment['CGO_ENABLED'] = '1'
    architectures = ['arm64', 'amd64']
    outputs = []
    for architecture in architectures:
        directory = root / 'native' / 'build' / 'macos' / architecture
        headers = directory / 'Headers'
        headers.mkdir(parents=True, exist_ok=True)
        output = directory / 'libDuanjuCore.a'
        build_env = environment | {
            'GOOS': 'darwin', 'GOARCH': architecture,
            'CGO_CFLAGS': '-mmacosx-version-min=26.0',
            'CGO_LDFLAGS': '-mmacosx-version-min=26.0',
        }
        run([go, 'build', '-trimpath', '-buildmode=c-archive',
             '-ldflags=-s -w -X duanjuapp/native/core.buildAllSources=true',
             '-o', str(output), './bridge'], cwd=root / 'native', env=build_env)
        shutil.copy2(output.with_suffix('.h'), headers / 'DuanjuCore.h')
        outputs.append(output)
    headers = root / 'native' / 'build' / 'macos' / 'Headers'
    headers.mkdir(parents=True, exist_ok=True)
    shutil.copy2(outputs[0].parent / 'Headers' / 'DuanjuCore.h', headers / 'DuanjuCore.h')
    universal = root / 'native' / 'build' / 'macos' / 'libDuanjuCore.a'
    if len(outputs) > 1:
        run(['xcrun', 'lipo', '-create', *[str(value) for value in outputs], '-output', str(universal)])
    else:
        shutil.copy2(outputs[0], universal)
    print('已生成 macOS 核心：' + str(universal), flush=True)


def build_updater():
    go = shutil.which('go')
    if not go:
        raise SystemExit('请安装 Go。')
    environment = os.environ.copy()
    environment.setdefault('GOPROXY', 'https://goproxy.cn,direct')
    environment.setdefault('GOSUMDB', 'off')
    environment['CGO_ENABLED'] = '0'
    directory = root / 'native' / 'build' / 'macos-updater'
    directory.mkdir(parents=True, exist_ok=True)
    outputs = []
    for architecture in ('arm64', 'amd64'):
        output = directory / f'ZhenHaokanUpdater-{architecture}'
        build_env = environment | {'GOOS': 'darwin', 'GOARCH': architecture}
        run([go, 'build', '-trimpath', '-ldflags=-s -w', '-o', str(output), './cmd/macos_updater'],
            cwd=root / 'native', env=build_env)
        outputs.append(output)
    helper = project_dir / 'Helpers' / 'ZhenHaokanUpdater.app'
    executable = helper / 'Contents' / 'MacOS' / 'ZhenHaokanUpdater'
    executable.parent.mkdir(parents=True, exist_ok=True)
    (helper / 'Contents' / 'Resources').mkdir(parents=True, exist_ok=True)
    if len(outputs) > 1:
        run(['xcrun', 'lipo', '-create', *[str(value) for value in outputs], '-output', str(executable)])
    else:
        shutil.copy2(outputs[0], executable)
    executable.chmod(0o755)
    (helper / 'Contents' / 'Info.plist').write_text(UPDATER_INFO, encoding='utf-8')
    (helper / 'Contents' / 'PkgInfo').write_text('APPL????', encoding='ascii')
    print('已生成更新助手：' + str(helper), flush=True)


def build_app(configuration, destination):
    run(['xcodebuild', '-project', str(project_file), '-scheme', 'ZhenHaokanMac',
         '-configuration', configuration, '-destination', destination,
         '-derivedDataPath', str(derived_data), 'CODE_SIGNING_ALLOWED=YES'])


def app_path(configuration):
    products = derived_data / 'Build' / 'Products' / configuration
    apps = sorted(path for path in products.glob('*.app') if path.is_dir())
    if not apps:
        return products / '真好看.app'
    return apps[0]


def main():
    parser = argparse.ArgumentParser(description='构建真好看 macOS 原生版')
    parser.add_argument('--no-core', action='store_true', help='跳过 Go 核心重编')
    parser.add_argument('--no-project', action='store_true', help='跳过 XcodeGen')
    parser.add_argument('--no-updater', action='store_true', help='跳过更新助手重编')
    parser.add_argument('--configuration', default='Debug', choices=['Debug', 'Release'])
    parser.add_argument('--run', action='store_true', help='构建后启动')
    parser.add_argument('--screenshot', metavar='PNG', help='启动后截图')
    options = parser.parse_args()
    ensure_tools()
    prepare_ffmpeg_frameworks()
    if not options.no_updater:
        build_updater()
    if not options.no_core:
        print('重编 macOS Go 核心（全站源）…', flush=True)
        build_core()
    if not options.no_project:
        run(['xcodegen', 'generate', '--spec', str(project_dir / 'project.yml'), '--project', str(project_dir)])
    build_app(options.configuration, 'platform=macOS')
    if options.run:
        application = app_path(options.configuration)
        run(['open', '-n', str(application)])
    if options.screenshot:
        import time
        time.sleep(6)
        run(['screencapture', '-x', options.screenshot])
    print('已编译 macOS 产物：' + str(app_path(options.configuration)))


if __name__ == '__main__':
    try:
        main()
    except subprocess.CalledProcessError as error:
        print('构建失败：' + ' '.join(str(value) for value in error.cmd), file=sys.stderr)
        sys.exit(error.returncode or 1)
