//go:build linux

package main

import (
	"fmt"
	"os"
	"strings"
	"syscall"
)

// كود الجهاز على لينكس/ماك زي المواصفة (٦): /etc/machine-id وبعده معرّف
// نظام الملفات لـ /، وكل واحد على حدة لو التاني مش مقروء.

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
	// نفس القيمة اللي بايثون بيرجّعها في os.statvfs("/").f_fsid
	return fmt.Sprintf("vol:%d", uint64(uint32(st.Fsid.X__val[0]))|uint64(uint32(st.Fsid.X__val[1]))<<32)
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
