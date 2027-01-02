//go:build windows

package keyring

func acquireConfigLock(path string) (func(), error) {
	return func() {}, nil
}
