//go:build !unix

package core

import "errors"

var errLocked = errors.New("locked")

func lockFile(string, bool) (func(), error) {
	return nil, errors.New("berth can only manage apps on a Linux server")
}
