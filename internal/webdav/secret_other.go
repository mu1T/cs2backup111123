//go:build !windows

package webdav

type unsupportedSecretProtector struct{}

func defaultSecretProtector() SecretProtector {
	return unsupportedSecretProtector{}
}

func (unsupportedSecretProtector) Protect(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	return "", ErrDPAPIUnsupported
}

func (unsupportedSecretProtector) Unprotect(cipher string) (string, error) {
	if cipher == "" {
		return "", nil
	}
	return "", ErrDPAPIUnsupported
}
