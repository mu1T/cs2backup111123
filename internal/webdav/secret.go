package webdav

import (
	"errors"
	"sync"
)

// DPAPIPrefix marks passwords protected with Windows DPAPI + base64 encoding.
const DPAPIPrefix = "dpapi:"

// ErrDPAPIUnsupported is returned on non-Windows platforms when no custom SecretProtector is injected.
var ErrDPAPIUnsupported = errors.New("windows DPAPI credential protection is not supported on this platform")

// SecretProtector encrypts and decrypts sensitive credentials for persistence at rest.
type SecretProtector interface {
	Protect(plain string) (string, error)
	Unprotect(cipher string) (string, error)
}

var (
	secretProtectorMu       sync.RWMutex
	secretProtectorOverride SecretProtector
)

// ActiveSecretProtector returns the currently active SecretProtector (test override or OS default).
func ActiveSecretProtector() SecretProtector {
	secretProtectorMu.RLock()
	p := secretProtectorOverride
	secretProtectorMu.RUnlock()
	if p != nil {
		return p
	}
	return defaultSecretProtector()
}

// SetSecretProtectorForTesting installs a custom SecretProtector in a thread-safe manner
// and returns a restore callback that reverts to the previous protector.
func SetSecretProtectorForTesting(p SecretProtector) func() {
	secretProtectorMu.Lock()
	prev := secretProtectorOverride
	secretProtectorOverride = p
	secretProtectorMu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			secretProtectorMu.Lock()
			secretProtectorOverride = prev
			secretProtectorMu.Unlock()
		})
	}
}

// ProtectSecret encrypts a plaintext credential using the active SecretProtector.
func ProtectSecret(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	return ActiveSecretProtector().Protect(plain)
}

// UnprotectSecret decrypts a protected credential using the active SecretProtector.
func UnprotectSecret(cipher string) (string, error) {
	if cipher == "" {
		return "", nil
	}
	return ActiveSecretProtector().Unprotect(cipher)
}
