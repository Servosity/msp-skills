// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cliutil

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

// GlobalCredentialUpdate pins the destination directory while a caller holds the
// credential writer lock. Only the replacement published by this update can roll back.
type GlobalCredentialUpdate struct {
	root                        *os.Root
	path, name                  string
	original, target, published os.FileInfo
	previous                    []byte
	link                        string
	digest                      [sha256.Size]byte
}

func (u *GlobalCredentialUpdate) Close() error { return u.root.Close() }

func ReplaceGlobalCredentials(path string, creds *Credentials) (*GlobalCredentialUpdate, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	u := &GlobalCredentialUpdate{root: root, path: path, name: filepath.Base(path)}
	if err := u.capture(); err != nil {
		root.Close()
		return nil, err
	}
	data, err := toml.Marshal(credentialsFileFrom(creds))
	if err == nil {
		u.published, err = u.publish(data, 0o600, u.original)
	}
	if err != nil {
		root.Close()
		return nil, err
	}
	u.digest = sha256.Sum256(data)
	return u, nil
}

func (u *GlobalCredentialUpdate) checkDir() error {
	f, err := u.root.Open(".")
	if err != nil {
		return err
	}
	defer f.Close()
	if err := verifyCredentialUpdateDir(f, filepath.Dir(u.path)); err != nil {
		return err
	}
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	named, err := os.Stat(filepath.Dir(u.path))
	if err != nil {
		return err
	}
	if !os.SameFile(fi, named) {
		return errors.New("credential directory changed")
	}
	return nil
}

func (u *GlobalCredentialUpdate) capture() error {
	if err := u.checkDir(); err != nil {
		return err
	}
	fi, err := u.root.Lstat(u.name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	u.original = fi
	if fi.Mode()&os.ModeSymlink != 0 {
		u.link, err = u.root.Readlink(u.name)
		if err != nil {
			return err
		}
	} else if !fi.Mode().IsRegular() || isReparsePoint(fi) {
		return errors.New("credentials entry is not a regular file or supported alias")
	}
	u.previous, u.target, err = readTrustedSnapshot(u.originalTargetPath())
	if err != nil {
		return err
	}
	if u.link == "" && !os.SameFile(fi, u.target) {
		return errors.New("credentials changed during snapshot")
	}
	return u.checkEntry(fi)
}

// The access verdict, identity, mode and bytes all come from one open file.
// Aliases are followed only for reading. Neither publishing nor rollback writes through one.
func readTrustedSnapshot(path string) ([]byte, os.FileInfo, error) {
	f, err := openConfigForRead(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, nil, errors.New("credential snapshot is not regular")
	}
	if err := verifyPrivateCredentialFile(f, path); err != nil {
		return nil, nil, err
	}
	b, err := io.ReadAll(f)
	return b, fi, err
}

func (u *GlobalCredentialUpdate) checkEntry(expected os.FileInfo) error {
	if err := u.checkDir(); err != nil {
		return err
	}
	fi, err := u.root.Lstat(u.name)
	if expected == nil && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if expected == nil || !os.SameFile(fi, expected) {
		return errors.New("credentials entry changed during update")
	}
	return nil
}

func (u *GlobalCredentialUpdate) publish(data []byte, mode os.FileMode, expected os.FileInfo) (os.FileInfo, error) {
	name, err := explicitTempName(u.name)
	if err != nil {
		return nil, err
	}
	f, err := u.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	defer u.root.Remove(name)
	defer f.Close()
	if err := f.Chmod(mode); err != nil {
		return nil, err
	}
	if err := verifyPrivateCredentialFile(f, u.path); err != nil {
		return nil, err
	}
	if _, err := f.Write(data); err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	if err := u.checkEntry(expected); err != nil {
		return nil, err
	}
	if err := renameInRoot(u.root, name, u.name); err != nil {
		return nil, err
	}
	return info, nil
}

func (u *GlobalCredentialUpdate) Restore() error {
	if err := u.checkEntry(u.published); err != nil {
		return err
	}
	cur, info, err := readTrustedSnapshot(u.path)
	if err != nil {
		return err
	}
	if !os.SameFile(info, u.published) || sha256.Sum256(cur) != u.digest {
		return errors.New("refusing to replace changed credentials")
	}
	if u.original == nil {
		if err := u.checkEntry(u.published); err != nil {
			return err
		}
		return u.root.Remove(u.name)
	}
	if u.link == "" {
		_, err := u.publish(u.previous, u.target.Mode().Perm(), u.published)
		return err
	}
	b, fi, err := readTrustedSnapshot(u.originalTargetPath())
	if err != nil {
		return err
	}
	if !os.SameFile(u.target, fi) || !bytes.Equal(b, u.previous) {
		return errors.New("credential alias target changed during update")
	}
	name, err := explicitTempName(u.name)
	if err != nil {
		return err
	}
	if err := u.root.Symlink(u.link, name); err != nil {
		return err
	}
	defer u.root.Remove(name)
	if err := u.checkEntry(u.published); err != nil {
		return err
	}
	return renameInRoot(u.root, name, u.name)
}

func (u *GlobalCredentialUpdate) originalTargetPath() string {
	if u.link == "" {
		return u.path
	}
	if filepath.IsAbs(u.link) {
		return u.link
	}
	// Retain '..' after a symlink component for the filesystem to resolve.
	return filepath.Dir(u.path) + string(os.PathSeparator) + u.link
}
