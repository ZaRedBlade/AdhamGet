//go:build windows

// AdhamGet Setup: installs AdhamGet for the current user (no admin rights needed).
// Build it with build.sh in the repository root; payload/ is filled by that script.
package main

import (
	"embed"
	"encoding/base64"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
)

//go:embed payload
var payload embed.FS

const (
	appName = "AdhamGet"
	version = "1.4.0"
	regKey  = `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\AdhamGet`
	runKey  = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
)

func ps(script string) (string, error) {
	u := utf16.Encode([]rune(script))
	b := make([]byte, 0, len(u)*2)
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	c := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", base64.StdEncoding.EncodeToString(b))
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := c.CombinedOutput()
	return string(out), err
}

func run(name string, args ...string) {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	c.Run()
}

// ask shows a Yes/No box (right-to-left). Returns true for Yes.
func ask(text, title string) bool {
	out, _ := ps(fmt.Sprintf(`Add-Type -AssemblyName System.Windows.Forms; [int][System.Windows.Forms.MessageBox]::Show('%s','%s',[System.Windows.Forms.MessageBoxButtons]::YesNo,[System.Windows.Forms.MessageBoxIcon]::Question,[System.Windows.Forms.MessageBoxDefaultButton]::Button1,[System.Windows.Forms.MessageBoxOptions]::RtlReading -bor [System.Windows.Forms.MessageBoxOptions]::RightAlign)`, q(text), q(title)))
	return strings.Contains(out, "6")
}

func info(text, title string) {
	ps(fmt.Sprintf(`Add-Type -AssemblyName System.Windows.Forms; [void][System.Windows.Forms.MessageBox]::Show('%s','%s',[System.Windows.Forms.MessageBoxButtons]::OK,[System.Windows.Forms.MessageBoxIcon]::Information,[System.Windows.Forms.MessageBoxDefaultButton]::Button1,[System.Windows.Forms.MessageBoxOptions]::RtlReading -bor [System.Windows.Forms.MessageBoxOptions]::RightAlign)`, q(text), q(title)))
}

func q(s string) string { return strings.ReplaceAll(s, "'", "''") }

func installDir() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", appName)
}

func shortcut(lnk, target, args, icon, desc string) {
	ps(fmt.Sprintf(`$s=(New-Object -ComObject WScript.Shell).CreateShortcut('%s');$s.TargetPath='%s';$s.Arguments='%s';$s.IconLocation='%s';$s.Description='%s';$s.WorkingDirectory='%s';$s.Save()`,
		q(lnk), q(target), q(args), q(icon), q(desc), q(filepath.Dir(target))))
}

func paths() (start, desktop string) {
	start = filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs`, appName)
	desktop = filepath.Join(os.Getenv("USERPROFILE"), "Desktop", appName+".lnk")
	return
}

func install(autostart bool) error {
	dir := installDir()
	run("taskkill", "/F", "/IM", "AdhamGet.exe")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	err := fs.WalkDir(payload, "payload", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(p, "payload"), "/")
		dst := filepath.Join(dir, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		b, err := payload.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, b, 0o644)
	})
	if err != nil {
		return err
	}
	// uninstaller = this same program started with /uninstall
	self, _ := os.Executable()
	if b, err := os.ReadFile(self); err == nil {
		os.WriteFile(filepath.Join(dir, "Uninstall.exe"), b, 0o755)
	}
	exe := filepath.Join(dir, "AdhamGet.exe")
	start, desktop := paths()
	os.MkdirAll(start, 0o755)
	shortcut(filepath.Join(start, "AdhamGet.lnk"), exe, "", exe+",0", "AdhamGet - Adham Elzorkani")
	shortcut(desktop, exe, "", exe+",0", "AdhamGet - Adham Elzorkani")
	shortcut(filepath.Join(start, "AdhamGet browser extension folder.lnk"), filepath.Join(os.Getenv("WINDIR"), "explorer.exe"), filepath.Join(dir, "extension"), exe+",0", "AdhamGet browser extension")
	shortcut(filepath.Join(start, "AdhamGet logs.lnk"), filepath.Join(os.Getenv("WINDIR"), "explorer.exe"), filepath.Join(os.Getenv("LOCALAPPDATA"), appName, "logs"), exe+",0", "AdhamGet log files")
	shortcut(filepath.Join(start, "Uninstall AdhamGet.lnk"), filepath.Join(dir, "Uninstall.exe"), "/uninstall", exe+",0", "Uninstall AdhamGet")
	run("reg", "add", regKey, "/v", "DisplayName", "/d", "AdhamGet", "/f")
	run("reg", "add", regKey, "/v", "DisplayVersion", "/d", version, "/f")
	run("reg", "add", regKey, "/v", "Publisher", "/d", "Adham Elzorkani", "/f")
	run("reg", "add", regKey, "/v", "InstallLocation", "/d", dir, "/f")
	run("reg", "add", regKey, "/v", "DisplayIcon", "/d", exe, "/f")
	run("reg", "add", regKey, "/v", "UninstallString", "/d", `"`+filepath.Join(dir, "Uninstall.exe")+`" /uninstall`, "/f")
	run("reg", "add", regKey, "/v", "NoModify", "/t", "REG_DWORD", "/d", "1", "/f")
	run("reg", "add", regKey, "/v", "NoRepair", "/t", "REG_DWORD", "/d", "1", "/f")
	if autostart {
		run("reg", "add", runKey, "/v", appName, "/d", `"`+exe+`" -nogui`, "/f")
	} else {
		run("reg", "delete", runKey, "/v", appName, "/f")
	}
	return nil
}

func uninstall(silent bool) {
	if !silent && !ask("هل تريد إزالة AdhamGet من هذا الجهاز؟\n(ملفاتك التي نزّلتها لن تُحذف)", "AdhamGet") {
		return
	}
	run("taskkill", "/F", "/IM", "AdhamGet.exe")
	start, desktop := paths()
	os.RemoveAll(start)
	os.Remove(desktop)
	run("reg", "delete", regKey, "/f")
	run("reg", "delete", runKey, "/v", appName, "/f")
	dir := installDir()
	// the running uninstaller cannot delete itself: let cmd do it after exit
	c := exec.Command("cmd", "/c", "ping 127.0.0.1 -n 3 >nul & rmdir /s /q \""+dir+"\"")
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	c.Start()
	if !silent {
		info("تمت إزالة AdhamGet. (بياناتك وتنزيلاتك لم تُحذف)", "AdhamGet")
	}
}

func main() {
	silent, autostart, un := false, false, false
	for _, a := range os.Args[1:] {
		switch strings.ToLower(a) {
		case "/s", "/silent", "-s":
			silent = true
		case "/autostart":
			autostart = true
		case "/uninstall":
			un = true
		}
	}
	if un {
		uninstall(silent)
		return
	}
	if !silent {
		if !ask("مرحبًا بك في AdhamGet — برنامج التنزيل من تطوير أدهم الزرقاني.\n\nهل تريد تثبيت البرنامج الآن؟", "AdhamGet Setup") {
			return
		}
		autostart = ask("هل تريد تشغيل AdhamGet تلقائيًا مع ويندوز؟\n(مفيد حتى تعمل إضافة المتصفح دائمًا)", "AdhamGet Setup")
	}
	if err := install(autostart); err != nil {
		if !silent {
			info("فشل التثبيت: "+err.Error(), "AdhamGet Setup")
		}
		os.Exit(1)
	}
	exe := filepath.Join(installDir(), "AdhamGet.exe")
	if !silent {
		info("تم تثبيت AdhamGet بنجاح.\n\nلتفعيل إضافة المتصفح: افتح قائمة ابدأ > «AdhamGet browser extension folder» واتبع ملف README داخل المجلد.", "AdhamGet Setup")
	}
	exec.Command(exe).Start()
}
