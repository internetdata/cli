//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// openShared opens path to read and write, creating it where there is none, and
// follows no link.
func openShared(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o666)
}

// ownPart refuses a file that is not a regular file owned by this account with
// a single link: in a shared folder, another account's file can be rewritten
// after verification, and a hard link would have Truncate empty what it names.
func ownPart(file *os.File, path string) error {
	return ownPartAs(file, path, os.Geteuid())
}

func ownPartAs(file *os.File, path string, euid int) error {
	st, err := file.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file; remove it, or name another file", path)
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	if euid >= 0 && uint64(sys.Uid) != uint64(euid) {
		return fmt.Errorf("%s belongs to another account; remove it, or name another file", path)
	}
	if sys.Nlink > 1 {
		return fmt.Errorf("%s has more than one link; remove it, or name another file", path)
	}
	return nil
}

// syncUnsupported reports whether err is a file system saying it cannot flush.
func syncUnsupported(err error) bool {
	return errors.Is(err, errors.ErrUnsupported) || errors.Is(err, syscall.EINVAL)
}

// rename is os.Rename.
func rename(from, to string) error {
	return os.Rename(from, to)
}

// whenFree is do, once: no other process keeps a file from being opened here.
func whenFree(do func() error) error {
	return do()
}
