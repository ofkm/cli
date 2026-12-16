//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd

package cli

import "os"

func readSecretFromFile(_ *os.File) (string, bool, error) {
	return "", false, nil
}
