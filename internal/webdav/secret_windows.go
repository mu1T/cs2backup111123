//go:build windows

package webdav

import (
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const cryptProtectUIForbidden = 0x1

var (
	modCrypt32             = windows.NewLazySystemDLL("crypt32.dll")
	procCryptProtectData   = modCrypt32.NewProc("CryptProtectData")
	procCryptUnprotectData = modCrypt32.NewProc("CryptUnprotectData")
)

type dpapiDataBlob struct {
	cbData uint32
	pbData *byte
}

type windowsDPAPIProtector struct{}

func defaultSecretProtector() SecretProtector {
	return windowsDPAPIProtector{}
}

func bytesToDPAPIBlob(b []byte) dpapiDataBlob {
	if len(b) == 0 {
		return dpapiDataBlob{}
	}
	return dpapiDataBlob{
		cbData: uint32(len(b)),
		pbData: &b[0],
	}
}

func (windowsDPAPIProtector) Protect(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}

	inBytes := []byte(plain)
	inBlob := bytesToDPAPIBlob(inBytes)
	var outBlob dpapiDataBlob

	r1, _, callErr := procCryptProtectData.Call(
		uintptr(unsafe.Pointer(&inBlob)),
		0,
		0,
		0,
		0,
		uintptr(cryptProtectUIForbidden),
		uintptr(unsafe.Pointer(&outBlob)),
	)
	runtime.KeepAlive(inBytes)
	if r1 == 0 {
		return "", fmt.Errorf("DPAPI CryptProtectData failed: %w", callErr)
	}
	defer func() {
		if outBlob.pbData != nil {
			if outBlob.cbData > 0 {
				buf := unsafe.Slice(outBlob.pbData, outBlob.cbData)
				clear(buf)
			}
			_, _ = windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(outBlob.pbData))))
		}
	}()

	if outBlob.cbData == 0 || outBlob.pbData == nil {
		return "", errors.New("DPAPI CryptProtectData returned empty buffer")
	}

	outBytes := make([]byte, outBlob.cbData)
	copy(outBytes, unsafe.Slice(outBlob.pbData, outBlob.cbData))
	return DPAPIPrefix + base64.StdEncoding.EncodeToString(outBytes), nil
}

func (windowsDPAPIProtector) Unprotect(cipher string) (string, error) {
	if cipher == "" {
		return "", nil
	}
	if !strings.HasPrefix(cipher, DPAPIPrefix) {
		return "", errors.New("invalid DPAPI secret format: missing dpapi: prefix")
	}

	rawB64 := strings.TrimPrefix(cipher, DPAPIPrefix)
	if rawB64 == "" {
		return "", errors.New("invalid DPAPI secret format: empty ciphertext")
	}
	inBytes, err := base64.StdEncoding.DecodeString(rawB64)
	if err != nil {
		return "", fmt.Errorf("invalid DPAPI base64 payload: %w", err)
	}
	if len(inBytes) == 0 {
		return "", errors.New("invalid DPAPI secret format: empty decoded blob")
	}

	inBlob := bytesToDPAPIBlob(inBytes)
	var outBlob dpapiDataBlob

	r1, _, callErr := procCryptUnprotectData.Call(
		uintptr(unsafe.Pointer(&inBlob)),
		0,
		0,
		0,
		0,
		uintptr(cryptProtectUIForbidden),
		uintptr(unsafe.Pointer(&outBlob)),
	)
	runtime.KeepAlive(inBytes)
	if r1 == 0 {
		return "", fmt.Errorf("DPAPI CryptUnprotectData failed: %w", callErr)
	}
	defer func() {
		if outBlob.pbData != nil {
			if outBlob.cbData > 0 {
				buf := unsafe.Slice(outBlob.pbData, outBlob.cbData)
				clear(buf)
			}
			_, _ = windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(outBlob.pbData))))
		}
	}()

	if outBlob.cbData == 0 || outBlob.pbData == nil {
		return "", nil
	}
	outBytes := make([]byte, outBlob.cbData)
	copy(outBytes, unsafe.Slice(outBlob.pbData, outBlob.cbData))
	return string(outBytes), nil
}
