//go:build !windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

func configureCmd(*exec.Cmd) {}

// moveNoReplace refuses an existing destination using atomic hardlink when supported.
func moveNoReplace(from, to string) error {
	err := os.Link(from, to)
	if err == nil {
		_ = os.Remove(from)
		return nil
	}
	if os.IsExist(err) {
		return err
	}
	if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EXDEV) || errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EOPNOTSUPP) {
		if _, statErr := os.Stat(to); statErr == nil {
			return os.ErrExist
		}
		return os.Rename(from, to)
	}
	return err
}
