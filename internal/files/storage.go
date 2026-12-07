package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

var (
	ErrObjectNotFound = errors.New("file object not found")
	ErrSizeMismatch   = errors.New("file object size mismatch")
	ErrNotSupported   = errors.New("operation is not supported by this store")
)

type ObjectStore interface {
	Put(context.Context, string, io.Reader, int64, string) error
	Get(context.Context, string) (io.ReadCloser, error)
	Stage(context.Context, string) (*os.File, func() error, error)
	InspectStage(context.Context, string) (int64, func(), error)
	FenceAndDelete(context.Context, string) error
	ProvesSuccessfulPut() bool
	PublicationProvider() string
	Head(context.Context, string) (ObjectInfo, error)
	// RequiresCompletion reports whether a content write leaves the file pending
	// until Complete verifies the stored object.
	RequiresCompletion() bool
	PresignGet(context.Context, string, time.Duration) (string, error)
}

type ObjectInfo struct {
	Size        int64
	ContentType string
}

func NewStore(ctx context.Context, cfg config.Storage, logger *slog.Logger) (ObjectStore, error) {
	if cfg.Driver == config.StorageS3 {
		if !cfg.S3ConfirmedPutSemantics || !cfg.S3VersionedSnapshots {
			logger.WarnContext(ctx, "S3 file writes blocked: verify PUT and immutable versioned snapshot guarantees before enabling STORAGE_S3_CONFIRMED_PUT_SEMANTICS and STORAGE_S3_VERSIONED_SNAPSHOTS")
		}
		return newS3Store(ctx, cfg)
	}
	return newLocalStore(cfg.LocalPath)
}

type localStore struct{ root string }

func newLocalStore(root string) (*localStore, error) {
	if err := os.MkdirAll(root, 0o750); err != nil {
		return nil, err
	}
	return &localStore{root: root}, nil
}

func (s *localStore) Put(_ context.Context, key string, source io.Reader, size int64, _ string) error {
	target, err := s.path(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return err
	}
	lock, err := lockLocalObject(target)
	if err != nil {
		return err
	}
	defer unlockLocalObject(lock)
	info, err := lock.Stat()
	if err != nil {
		return err
	}
	if info.Size() != 0 {
		return ErrNotReady
	}
	temporary, err := os.OpenFile(target+".upload", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	temporaryName := temporary.Name()
	defer os.Remove(temporaryName)
	count, copyErr := io.Copy(temporary, io.LimitReader(source, size+1))
	if copyErr != nil {
		temporary.Close()
		return copyErr
	}
	if count != size {
		temporary.Close()
		return ErrSizeMismatch
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryName, target)
}

func stageAt(target string) (*os.File, func() error, error) {
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return nil, nil, err
	}
	lock, err := lockLocalObject(target + ".stage")
	if err != nil {
		return nil, nil, err
	}
	info, err := lock.Stat()
	if err != nil || info.Size() != 0 {
		unlockLocalObject(lock)
		if err != nil {
			return nil, nil, err
		}
		return nil, nil, ErrNotReady
	}
	file, err := os.OpenFile(target+".stage", os.O_CREATE|os.O_TRUNC|os.O_RDWR, 0o600)
	if err != nil {
		unlockLocalObject(lock)
		return nil, nil, err
	}
	return file, func() error {
		closeErr := file.Close()
		removeErr := os.Remove(target + ".stage")
		var syncErr error
		if removeErr == nil {
			var dir *os.File
			dir, syncErr = os.Open(filepath.Dir(target))
			if syncErr == nil {
				syncErr = errors.Join(dir.Sync(), dir.Close())
			}
		}
		unlockLocalObject(lock)
		return errors.Join(closeErr, removeErr, syncErr)
	}, nil
}

func (s *localStore) Stage(_ context.Context, key string) (*os.File, func() error, error) {
	target, err := s.path(key)
	if err != nil {
		return nil, nil, err
	}
	return stageAt(target)
}

func (s *localStore) recoverStage(key string, reserved int64) (release func(), err error) {
	target, err := s.path(key)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return nil, err
	}
	lock, err := lockLocalObject(target + ".stage")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			unlockLocalObject(lock)
		}
	}()
	objectLock, err := lockLocalObject(target)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			unlockLocalObject(objectLock)
		}
	}()
	objectInfo, err := objectLock.Stat()
	if err != nil {
		return nil, err
	}
	if objectInfo.Size() != 0 {
		return nil, ErrNotReady
	}
	info, err := lock.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() != 0 {
		return nil, ErrNotReady
	}
	for _, name := range []string{target, target + ".upload"} {
		if _, err := os.Lstat(name); err == nil {
			return nil, ErrNotSupported
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	stage := target + ".stage"
	info, err = os.Lstat(stage)
	if err == nil {
		if !info.Mode().IsRegular() || reserved < 0 || info.Size() > reserved {
			return nil, ErrSizeMismatch
		}
		if err := os.Remove(stage); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	dir, err := os.Open(filepath.Dir(target))
	if err != nil {
		return nil, err
	}
	if err := errors.Join(dir.Sync(), dir.Close()); err != nil {
		return nil, err
	}
	return func() {
		unlockLocalObject(objectLock)
		unlockLocalObject(lock)
	}, nil
}

func (s *localStore) InspectStage(_ context.Context, key string) (int64, func(), error) {
	target, err := s.path(key)
	if err != nil {
		return 0, nil, err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return 0, nil, err
	}
	stageLock, err := lockLocalObject(target + ".stage")
	if err != nil {
		return 0, nil, err
	}
	lock, err := lockLocalObject(target)
	if err != nil {
		unlockLocalObject(stageLock)
		return 0, nil, err
	}
	release := func() {
		unlockLocalObject(lock)
		unlockLocalObject(stageLock)
	}
	var maximum int64
	for _, name := range []string{target + ".stage", target + ".upload", target} {
		info, err := os.Stat(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			release()
			return 0, nil, err
		}
		if !info.Mode().IsRegular() {
			release()
			return 0, nil, ErrNotSupported
		}
		if info.Size() > maximum {
			maximum = info.Size()
		}
	}
	return maximum, release, nil
}

func s3Stage(key string) (*os.File, func() error, error) {
	sum := sha256.Sum256([]byte(key))
	return stageAt(filepath.Join(os.TempDir(), "dynamis-file-staging", hex.EncodeToString(sum[:])))
}

func lockLocalObject(target string) (*os.File, error) {
	lock, err := os.OpenFile(target+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		lock.Close()
		return nil, err
	}
	return lock, nil
}

func unlockLocalObject(lock *os.File) {
	_ = unix.Flock(int(lock.Fd()), unix.LOCK_UN)
	_ = lock.Close()
}

func (s *localStore) FenceAndDelete(_ context.Context, key string) error {
	target, err := s.path(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return err
	}
	stageLock, err := lockLocalObject(target + ".stage")
	if err != nil {
		return err
	}
	defer unlockLocalObject(stageLock)
	if _, err := stageLock.WriteAt([]byte{1}, 0); err != nil {
		return err
	}
	if err := stageLock.Sync(); err != nil {
		return err
	}
	lock, err := lockLocalObject(target)
	if err != nil {
		return err
	}
	defer unlockLocalObject(lock)
	if _, err := lock.WriteAt([]byte{1}, 0); err != nil {
		return err
	}
	if err := lock.Sync(); err != nil {
		return err
	}
	for _, name := range []string{target, target + ".upload", target + ".stage"} {
		if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	dir, err := os.Open(filepath.Dir(target))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func (s *localStore) Get(_ context.Context, key string) (io.ReadCloser, error) {
	path, err := s.path(key)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrObjectNotFound
	}
	return file, err
}

func (s *localStore) Head(_ context.Context, key string) (ObjectInfo, error) {
	path, err := s.path(key)
	if err != nil {
		return ObjectInfo{}, err
	}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return ObjectInfo{}, ErrObjectNotFound
	}
	if err != nil {
		return ObjectInfo{}, err
	}
	return ObjectInfo{Size: info.Size()}, nil
}

func (*localStore) RequiresCompletion() bool { return false }

func (*localStore) ProvesSuccessfulPut() bool { return true }

func (s *localStore) PublicationProvider() string { return "local:" + s.root }

func (*localStore) PresignGet(context.Context, string, time.Duration) (string, error) {
	return "", ErrNotSupported
}

func (s *localStore) path(key string) (string, error) {
	if key == "" || strings.ContainsAny(key, "\\\x00") {
		return "", errors.New("invalid object key")
	}
	clean := filepath.Clean(filepath.FromSlash(key))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", errors.New("invalid object key")
	}
	return filepath.Join(s.root, clean), nil
}
