package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
)

type snapshotStore interface {
	openSnapshot(context.Context, string) (*localSnapshot, error)
}

type localSnapshot struct {
	file    *os.File
	reader  io.Reader
	lock    *os.File
	path    string
	version string
	size    int64
}

func objectVersion(info os.FileInfo) (string, error) {
	if !info.Mode().IsRegular() || info.Sys() == nil {
		return "", ErrNotSupported
	}
	stat := reflect.Indirect(reflect.ValueOf(info.Sys()))
	if !stat.IsValid() || stat.Kind() != reflect.Struct {
		return "", ErrNotSupported
	}
	dev, ino := stat.FieldByName("Dev"), stat.FieldByName("Ino")
	changed := stat.FieldByName("Ctim")
	if !changed.IsValid() {
		changed = stat.FieldByName("Ctimespec")
	}
	if !dev.IsValid() || !ino.IsValid() || !changed.IsValid() || !dev.CanInterface() || !ino.CanInterface() || !changed.CanInterface() {
		return "", ErrNotSupported
	}
	return fmt.Sprintf("%v:%v:%v:%d:%d", dev.Interface(), ino.Interface(), changed.Interface(), info.Size(), info.ModTime().UnixNano()), nil
}

func (s *localStore) openSnapshot(ctx context.Context, key string) (*localSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path, err := s.path(key)
	if err != nil {
		return nil, err
	}
	lock, err := lockLocalObject(path)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		unlockLocalObject(lock)
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrObjectNotFound
		}
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		unlockLocalObject(lock)
		return nil, err
	}
	version, err := objectVersion(info)
	if err != nil {
		file.Close()
		unlockLocalObject(lock)
		return nil, err
	}
	snapshot := &localSnapshot{file: file, reader: file, lock: lock, path: path, version: version, size: info.Size()}
	if err := snapshot.check(); err != nil {
		snapshot.close()
		return nil, err
	}
	return snapshot, nil
}

func (s *localSnapshot) check() error {
	opened, err := s.file.Stat()
	if err != nil {
		return err
	}
	current, err := os.Stat(s.path)
	if err != nil {
		return err
	}
	openedVersion, err := objectVersion(opened)
	if err != nil {
		return err
	}
	currentVersion, err := objectVersion(current)
	if err != nil {
		return err
	}
	if openedVersion != s.version || currentVersion != s.version {
		return ErrNotReady
	}
	return nil
}

func (s *localSnapshot) close() error {
	err := s.file.Close()
	unlockLocalObject(s.lock)
	return err
}
