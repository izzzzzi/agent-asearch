//go:build !windows

package session

import (
	"os"
	"syscall"
)

func lockRegistry() (*os.File, error) {
	f, err := os.OpenFile(registryPath()+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
