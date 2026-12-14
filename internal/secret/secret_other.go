//go:build !windows

package secret

import "errors"

// ErrUnsupported is returned on platforms without a per-user secret store.
var ErrUnsupported = errors.New("secret: التخزين المشفّر متاح على ويندوز بس")

func Protect(plain []byte) ([]byte, error)  { return nil, ErrUnsupported }
func Unprotect(blob []byte) ([]byte, error) { return nil, ErrUnsupported }

// Available reports whether this build can store secrets.
func Available() bool { return false }
