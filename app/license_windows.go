//go:build windows

package main

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

// كود الجهاز على ويندوز زي المواصفة (٦): MachineGuid من الريجستري (عرض 64-بت)
// وبعدها الرقم التسلسلي لدريف النظام، وكل واحد على حدة لو التاني مش مقروء.

var (
	advapi32           = syscall.NewLazyDLL("advapi32.dll")
	procRegGetValueW   = advapi32.NewProc("RegGetValueW")
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	procGetVolumeInfoW = kernel32.NewProc("GetVolumeInformationW")
)

const (
	hkeyLocalMachine    = 0x80000002
	rrfRTRegSz          = 0x00000002
	rrfSubKeyWow6464Key = 0x00010000
)

func machineGUID() string {
	sub, err := syscall.UTF16PtrFromString(`SOFTWARE\Microsoft\Cryptography`)
	if err != nil {
		return ""
	}
	val, err := syscall.UTF16PtrFromString("MachineGuid")
	if err != nil {
		return ""
	}
	buf := make([]uint16, 512)
	size := uint32(len(buf) * 2)
	r, _, _ := procRegGetValueW.Call(
		uintptr(hkeyLocalMachine),
		uintptr(unsafe.Pointer(sub)),
		uintptr(unsafe.Pointer(val)),
		uintptr(rrfRTRegSz|rrfSubKeyWow6464Key),
		0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if r != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func volumeSerial() string {
	drive := os.Getenv("SystemDrive")
	if drive == "" {
		drive = "C:"
	}
	root, err := syscall.UTF16PtrFromString(drive + `\`)
	if err != nil {
		return ""
	}
	var serial uint32
	ok, _, _ := procGetVolumeInfoW.Call(
		uintptr(unsafe.Pointer(root)), 0, 0,
		uintptr(unsafe.Pointer(&serial)), 0, 0, 0, 0,
	)
	if ok == 0 {
		return ""
	}
	return fmt.Sprintf("vol:%d", serial)
}

func platformIDs() []string {
	var out []string
	if g := machineGUID(); g != "" {
		out = append(out, g)
	}
	if v := volumeSerial(); v != "" {
		out = append(out, v)
	}
	return out
}
