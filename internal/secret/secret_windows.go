//go:build windows

// Package secret keeps the router password out of the config file in clear
// text. On Windows it uses DPAPI (CryptProtectData), which ties the encrypted
// blob to the logged-on Windows account on this machine.
package secret

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

var (
	crypt32      = syscall.NewLazyDLL("crypt32.dll")
	kernel32     = syscall.NewLazyDLL("kernel32.dll")
	procProtect  = crypt32.NewProc("CryptProtectData")
	procUnprot  = crypt32.NewProc("CryptUnprotectData")
	procLocFree = kernel32.NewProc("LocalFree")
)

const cryptProtectUIForbidden = 0x1

type dataBlob struct {
	cbData uint32
	pbData *byte
}

func newBlob(b []byte) dataBlob {
	if len(b) == 0 {
		return dataBlob{}
	}
	return dataBlob{cbData: uint32(len(b)), pbData: &b[0]}
}

func (b dataBlob) bytes() []byte {
	if b.cbData == 0 || b.pbData == nil {
		return nil
	}
	out := make([]byte, b.cbData)
	copy(out, unsafe.Slice(b.pbData, b.cbData))
	return out
}

// Protect encrypts plain with the current Windows user's DPAPI key.
func Protect(plain []byte) ([]byte, error) {
	if len(plain) == 0 {
		return nil, errors.New("secret: empty value")
	}
	in := newBlob(plain)
	var out dataBlob
	ret, _, err := procProtect.Call(
		uintptr(unsafe.Pointer(&in)),
		0, 0, 0, 0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&out)),
	)
	if ret == 0 {
		return nil, fmt.Errorf("secret: CryptProtectData: %w", err)
	}
	defer procLocFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	return out.bytes(), nil
}

// Unprotect decrypts a blob produced by Protect for the same Windows user.
func Unprotect(blob []byte) ([]byte, error) {
	if len(blob) == 0 {
		return nil, errors.New("secret: empty blob")
	}
	in := newBlob(blob)
	var out dataBlob
	ret, _, err := procUnprot.Call(
		uintptr(unsafe.Pointer(&in)),
		0, 0, 0, 0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&out)),
	)
	if ret == 0 {
		return nil, fmt.Errorf("secret: CryptUnprotectData: %w", err)
	}
	defer procLocFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	return out.bytes(), nil
}

// Available reports whether this build can store secrets.
func Available() bool { return true }
