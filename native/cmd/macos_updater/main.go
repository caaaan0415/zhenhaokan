package main

import (
	"errors"
	"flag"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func main() {
	pid := flag.Int("pid", 0, "")
	dmg := flag.String("dmg", "", "")
	target := flag.String("target", "", "")
	flag.Parse()
	log.SetFlags(0)
	if err := run(*pid, *dmg, *target); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func run(pid int, dmg string, target string) error {
	record := openLog()
	defer record.Close()
	logger := log.New(record, "", log.LstdFlags)
	logger.Printf("pid=%d dmg=%s target=%s", pid, dmg, target)
	markReady()
	if err := waitExit(pid, 10*time.Second); err != nil {
		logger.Print(err)
		// 应用迟迟不退：请它退出再等一会，还不行就强制退出继续替换。
		_ = syscall.Kill(pid, syscall.SIGTERM)
		if err := waitExit(pid, 10*time.Second); err != nil {
			logger.Print("SIGTERM 超时，强制退出")
			_ = syscall.Kill(pid, syscall.SIGKILL)
			_ = waitExit(pid, 5*time.Second)
		}
	}
	time.Sleep(500 * time.Millisecond)
	if !validTarget(target) {
		err := errors.New("安装位置无效")
		logger.Print(err)
		return err
	}
	info, err := os.Stat(dmg)
	if err != nil || info.IsDir() {
		err = errors.New("找不到安装包")
		logger.Print(err)
		return err
	}
	mount, err := attach(dmg)
	if err != nil {
		logger.Print(err)
		return err
	}
	defer detach(mount)
	source, err := findApp(mount, filepath.Base(target))
	if err != nil {
		logger.Print(err)
		return err
	}
	if err := replace(source, target); err != nil {
		logger.Print(err)
		return err
	}
	_ = exec.Command("/usr/bin/xattr", "-cr", target).Run()
	sourceVersion := bundleVersion(source)
	targetVersion := bundleVersion(target)
	if err := exec.Command("/usr/bin/open", "-n", target).Run(); err != nil {
		logger.Print(err)
		return err
	}
	_ = os.RemoveAll(target + ".previous")
	_ = os.Remove(dmg)
	logger.Print("opened source=" + sourceVersion + " target=" + targetVersion)
	return nil
}

// 应用要等这个文件出现再退出，否则刚拉起的助手会被它一起带走。
func markReady() {
	_ = os.WriteFile("/tmp/zhenhaokan-updater.ready", []byte(time.Now().Format(time.RFC3339Nano)), 0o644)
}

func bundleVersion(app string) string {
	out, err := exec.Command("/usr/bin/defaults", "read", filepath.Join(app, "Contents/Info.plist"), "CFBundleVersion").Output()
	if err != nil {
		return "?"
	}
	return strings.TrimSpace(string(out))
}

func openLog() io.WriteCloser {
	file, err := os.OpenFile("/tmp/zhenhaokan-updater.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nopCloser{os.Stderr}
	}
	return file
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }

func waitExit(pid int, timeout time.Duration) error {
	if pid <= 0 {
		return nil
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return errors.New("等待当前应用退出超时")
}

func validTarget(target string) bool {
	cleaned := filepath.Clean(target)
	if cleaned != target || strings.Contains(target, "..") {
		return false
	}
	return strings.HasPrefix(cleaned, "/Applications/") && strings.HasSuffix(cleaned, ".app")
}

func attach(dmg string) (string, error) {
	out, err := exec.Command("/usr/bin/hdiutil", "attach", "-nobrowse", "-readonly", "-plist", dmg).Output()
	if err != nil {
		return "", errors.New("无法打开安装包")
	}
	mount := mountPoint(string(out))
	if mount == "" {
		return "", errors.New("无法打开安装包")
	}
	return mount, nil
}

func mountPoint(plist string) string {
	const key = "<key>mount-point</key>"
	index := strings.Index(plist, key)
	if index < 0 {
		return ""
	}
	rest := plist[index+len(key):]
	start := strings.Index(rest, "<string>")
	end := strings.Index(rest, "</string>")
	if start < 0 || end < start {
		return ""
	}
	return unescape(rest[start+len("<string>") : end])
}

func unescape(value string) string {
	replacer := strings.NewReplacer(
		"&amp;", "&",
		"&lt;", "<",
		"&gt;", ">",
		"&quot;", `"`,
		"&apos;", "'",
	)
	return replacer.Replace(value)
}

func detach(mount string) {
	_ = exec.Command("/usr/bin/hdiutil", "detach", mount, "-quiet").Run()
}

func findApp(mount string, want string) (string, error) {
	entries, err := os.ReadDir(mount)
	if err != nil {
		return "", errors.New("安装包里没有应用")
	}
	found := ""
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasSuffix(entry.Name(), ".app") {
			continue
		}
		path := filepath.Join(mount, entry.Name())
		if entry.Name() == want {
			return path, nil
		}
		if found == "" {
			found = path
		}
	}
	if found == "" {
		return "", errors.New("安装包里没有应用")
	}
	return found, nil
}

func replace(source string, target string) error {
	backup := target + ".previous"
	_ = os.RemoveAll(backup)
	_, statErr := os.Stat(target)
	if statErr == nil {
		if err := os.Rename(target, backup); err != nil {
			return errors.New("无法替换当前应用")
		}
	}
	if err := exec.Command("/usr/bin/ditto", source, target).Run(); err != nil {
		_ = os.RemoveAll(target)
		if _, backupErr := os.Stat(backup); backupErr == nil {
			_ = os.Rename(backup, target)
		}
		return errors.New("无法写入应用程序文件夹")
	}
	return nil
}
