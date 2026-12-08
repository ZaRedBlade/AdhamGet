//go:build !windows && !linux

package main

import (
	"fmt"
	"os"
	"strings"
	"syscall"
)

// كود الجهاز على ماك/بي إس دي: نفس ترتيب المواصفة (٦) — معرّف الجهاز ومعرّف
// نظام الملفات لـ /. على ويندوز ولينكس الأرقام بتطابق اللي البرامج التانية بتحسبه.

func machineID() string {
	for _, p := range []string{"/etc/machine-id", "/var/lib/dbus/machine-id"} {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if v := strings.TrimSpace(string(b)); v != "" {
			return v
		}
	}
	return ""
}

func rootFSType() string {
	var st syscall.Statfs_t
	if err := syscall.Statfs("/", &st); err != nil {
		return ""
	}
	return fmt.Sprintf("vol:%v", st.Fsid)
}

func platformIDs() []string {
	var out []string
	if v := machineID(); v != "" {
		out = append(out, v)
	}
	if v := rootFSType(); v != "" {
		out = append(out, v)
	}
	return out
}
