import argparse
import glob
import hashlib
import os
import shutil
import subprocess
import sys
import datetime
import tempfile
from pathlib import Path

from app_build import BuildVariant, add_variant_argument
from build_ios import build_core

root = Path(__file__).resolve().parents[1]
project_dir = root / 'ios_native'
project_file = project_dir / 'ZhenHaokan.xcodeproj'
derived_data = root / '.work' / 'ios-native' / 'DerivedData'
device_data = root / '.work' / 'ios-native' / 'DeviceData'
bundle_id = 'com.chenshengquan.zhenhaokan'


def run(arguments, **kwargs):
    print('+ ' + ' '.join(str(value) for value in arguments), flush=True)
    subprocess.run(arguments, check=True, **kwargs)


def ensure_tools():
    for tool in ('xcodebuild', 'xcodegen', 'xcrun'):
        if not shutil.which(tool):
            raise SystemExit(f'缺少 {tool}。请安装完整 Xcode 和 XcodeGen。')


FFMPEG_FRAMEWORKS = (
    'ffmpegkit', 'libavcodec', 'libavdevice', 'libavfilter',
    'libavformat', 'libavutil', 'libswresample', 'libswscale',
)


def prepare_ffmpeg_frameworks():
    destination = project_dir / 'Frameworks'
    destination.mkdir(exist_ok=True)
    missing = [name for name in FFMPEG_FRAMEWORKS
               if not (destination / f'{name}.xcframework').exists()]
    if not missing:
        return
    patterns = [
        str(Path.home() / '.pub-cache' / 'hosted' / '*' / 'ffmpeg_kit_flutter_new_min_gpl-*' / 'ios' / 'Frameworks'),
        str(root / 'ios' / 'Pods' / 'ffmpeg_kit_flutter_new_min_gpl' / 'Frameworks'),
    ]
    source = None
    for pattern in patterns:
        matches = sorted(glob.glob(pattern))
        if matches:
            source = Path(matches[-1])
            break
    if source is None:
        raise SystemExit('找不到 FFmpegKit 依赖。请先运行 flutter pub get，让 Flutter 版依赖下载 FFmpegKit。')
    for name in missing:
        origin = source / f'{name}.xcframework'
        if not origin.exists():
            raise SystemExit(f'FFmpegKit 缺少 {name}.xcframework，请重新获取 Flutter 依赖。')
        link = destination / f'{name}.xcframework'
        if link.is_symlink() or link.exists():
            link.unlink()
        link.symlink_to(origin)
    print('已链接 FFmpegKit 依赖：' + str(source), flush=True)


def generate_project():
    run(['xcodegen', 'generate', '--spec', str(project_dir / 'project.yml'), '--project', str(project_dir)])


def build_app(configuration, destination, derived, allow_signing, ad_hoc=False):
    arguments = [
        'xcodebuild',
        '-project', str(project_file),
        '-scheme', 'ZhenHaokan',
        '-configuration', configuration,
        '-destination', destination,
        '-derivedDataPath', str(derived),
    ]
    if allow_signing:
        arguments.extend(['-allowProvisioningUpdates', 'CODE_SIGN_STYLE=Automatic'])
        if os.environ.get('ZHK_BUNDLE_ID'):
            arguments.append('PRODUCT_BUNDLE_IDENTIFIER=' + os.environ['ZHK_BUNDLE_ID'])
    elif ad_hoc:
        arguments.extend(['CODE_SIGNING_ALLOWED=YES', 'CODE_SIGNING_REQUIRED=NO', 'CODE_SIGN_IDENTITY=-'])
    else:
        arguments.append('CODE_SIGNING_ALLOWED=NO')
    run(arguments)


def devices():
    try:
        output = subprocess.check_output(
            ['xcrun', 'devicectl', 'list', 'devices'], text=True, stderr=subprocess.STDOUT
        )
    except subprocess.CalledProcessError:
        return []
    result = []
    for line in output.splitlines():
        parts = line.split()
        if len(parts) < 5 or 'UDID' not in line:
            continue
        for index, part in enumerate(parts):
            if part == '(UDID)':
                result.append((parts[index - 1], ' '.join(parts[:index - 1])))
                break
    return result


def install_and_launch(udid, configuration):
    app = device_data / 'Build' / 'Products' / f'{configuration}-iphoneos' / 'ZhenHaokan.app'
    if not app.exists():
        raise SystemExit('没有找到真机产物，请先执行真机构建。')
    bundle_id = verify_device_app(app)
    run(['xcrun', 'devicectl', 'device', 'install', 'app', '--device', udid, str(app)])
    run(['xcrun', 'devicectl', 'device', 'process', 'launch', '--device', udid, bundle_id])
    print('已安装并启动：' + udid)


def project_setting(name, default):
    for line in (project_dir / 'project.yml').read_text(encoding='utf-8').splitlines():
        stripped = line.strip()
        if stripped.startswith(name + ':'):
            return stripped.split(':', 1)[1].strip().strip('"')
    return default


def verify_device_app(app):
    import plistlib
    run(['codesign', '--verify', '--deep', '--strict', str(app)])
    info = plistlib.loads((app / 'Info.plist').read_bytes())
    profile_path = app / 'embedded.mobileprovision'
    verified = subprocess.run(
        ['openssl', 'smime', '-verify', '-inform', 'DER', '-in', str(profile_path),
         '-noverify', '-out', os.devnull],
        capture_output=True,
    )
    if verified.returncode != 0:
        raise SystemExit('描述文件签名无效，请在 Xcode 中重新登录账号获取描述文件。')
    profile = plistlib.loads(subprocess.check_output([
        'security', 'cms', '-D', '-i', str(profile_path)]))
    identifier = profile.get('Entitlements', {}).get('application-identifier', '')
    bundle = info['CFBundleIdentifier']
    if identifier.split('.', 1)[-1] != bundle:
        raise SystemExit(f'描述文件覆盖 {identifier}，与应用标识 {bundle} 不一致。')
    if profile['ExpirationDate'] <= datetime.datetime.now(datetime.timezone.utc).replace(tzinfo=None):
        raise SystemExit('描述文件已过期，请在 Xcode 中更新签名。')
    return bundle


def package_ipa(configuration):
    app = device_data / 'Build' / 'Products' / f'{configuration}-iphoneos' / 'ZhenHaokan.app'
    if not app.exists():
        raise SystemExit('没有找到真机产物，请先执行真机构建。')
    verify_device_app(app)
    version = project_setting('MARKETING_VERSION', '0')
    build = project_setting('CURRENT_PROJECT_VERSION', '0')
    output = root / 'dist' / 'ios-native' / f'zhenhaokan-native-{version}+{build}-ios.ipa'
    output.parent.mkdir(parents=True, exist_ok=True)
    if output.exists():
        output.unlink()
    with tempfile.TemporaryDirectory() as workspace:
        payload = Path(workspace) / 'Payload'
        payload.mkdir()
        run(['ditto', str(app), str(payload / app.name)])
        run(['ditto', '-c', '-k', '--norsrc', '--noextattr', '--keepParent', str(payload), str(output)])
    digest = hashlib.sha256(output.read_bytes()).hexdigest()
    (output.parent / 'SHA256SUMS.txt').write_text(f'{digest}  {output.name}\n', encoding='ascii')
    print('安装包：' + str(output))
    return output


def main():
    parser = argparse.ArgumentParser(description='构建真好看 iOS 原生版（SwiftUI）')
    parser.add_argument('--simulator', action='store_true', help='构建并安装到 iOS 模拟器')
    parser.add_argument('--device', action='store_true', help='构建并安装到已连接的真机')
    parser.add_argument('--install', action='store_true', help='安装到真机（默认随 --device 执行）')
    parser.add_argument('--no-install', action='store_true', help='只构建真机产物，不安装')
    parser.add_argument('--ipa', action='store_true', help='构建真机产物并打包成 ipa')
    parser.add_argument('--udid', default='', help='指定真机 UDID')
    parser.add_argument('--configuration', default='Debug', choices=['Debug', 'Release'])
    parser.add_argument('--no-core', action='store_true', help='跳过 Go 核心重编')
    parser.add_argument('--no-project', action='store_true', help='跳过 XcodeGen')
    parser.add_argument('--screenshot', metavar='PNG', help='构建后抓取一张截图')
    add_variant_argument(parser)
    options = parser.parse_args()
    variant = BuildVariant(True)
    ensure_tools()
    prepare_ffmpeg_frameworks()
    if not options.no_core:
        print('重编 Go 核心（全站源）…', flush=True)
        build_core(True, variant)
    if not options.no_project:
        generate_project()
    if options.simulator:
        build_app(options.configuration, 'platform=iOS Simulator,name=iPhone 18 Pro,OS=27.0',
                  derived_data, allow_signing=False, ad_hoc=True)
        if options.screenshot:
            booted = subprocess.run(
                ['xcrun', 'simctl', 'list', 'devices', 'booted'], text=True,
                capture_output=True, check=False
            ).stdout
            udid = ''
            for line in booted.splitlines():
                marker = '(' + 'Booted' + ')'
                if marker in line:
                    udid = line.split('(')[-1].split(')')[0]
                    break
            if udid:
                app = derived_data / 'Build' / 'Products' / 'Debug-iphonesimulator' / 'ZhenHaokan.app'
                run(['xcrun', 'simctl', 'install', udid, str(app)])
                run(['xcrun', 'simctl', 'io', udid, 'screenshot', options.screenshot])
                print('截图：' + options.screenshot)
        return
    if options.device or options.ipa:
        build_app(options.configuration, 'generic/platform=iOS', device_data, allow_signing=True)
        if options.ipa:
            package_ipa(options.configuration)
        if not options.device:
            return
        udid = options.udid
        if not udid:
            found = devices()
            if not found:
                raise SystemExit('没有找到已连接的真机。')
            udid = found[0][0]
        if options.no_install:
            print('已编译真机产物：' + str(device_data))
        else:
            install_and_launch(udid, options.configuration)
        if options.screenshot:
            run(['xcrun', 'devicectl', 'device', 'capture', 'screenshot',
                 '--device', udid, '--destination', options.screenshot])
            print('截图：' + options.screenshot)
        return
    build_app(options.configuration, 'generic/platform=iOS', device_data, allow_signing=True)
    print('已编译真机产物（已签名、未安装）。')


if __name__ == '__main__':
    try:
        main()
    except subprocess.CalledProcessError as error:
        print('构建失败：' + ' '.join(str(value) for value in error.cmd), file=sys.stderr)
        sys.exit(error.returncode or 1)
