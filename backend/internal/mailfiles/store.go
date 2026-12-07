// Package mailfiles stores private original attachments, never public paths.
package mailfiles

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"regexp"
	"strings"
	"syscall"
	"time"
)

const MaxBytes = 25 << 20

var ErrCapacity = errors.New("attachment storage capacity exhausted")
var ErrIntegrity = errors.New("attachment integrity check failed")
var keyPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Object struct {
	Key, SHA256 string
	Size        int64
}
type Store struct {
	root           *os.Root
	quota, reserve int64
}

func Open(path string, quota, reserve int64) (*Store, error) {
	if quota < MaxBytes || reserve < 0 {
		return nil, errors.New("invalid attachment capacity")
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	return &Store{root: root, quota: quota, reserve: reserve}, nil
}
func (s *Store) Close() error { return s.root.Close() }

// A filesystem lock serializes all writers, including separate worker processes.
func (s *Store) locked(ctx context.Context, fn func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f, err := s.root.OpenFile(".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return fn()
}

func (s *Store) Put(ctx context.Context, data []byte) (Object, error) {
	var out Object
	if len(data) > MaxBytes {
		return out, ErrCapacity
	}
	err := s.locked(ctx, func() error {
		directory, err := s.root.Open(".")
		if err != nil {
			return err
		}
		defer directory.Close()
		var used int64
		objects := 0
		for {
			entries, e := directory.ReadDir(256)
			if e != nil && e != io.EOF {
				return e
			}
			for _, entry := range entries {
				if strings.HasSuffix(entry.Name(), ".blob") || strings.HasSuffix(entry.Name(), ".tmp") {
					objects++
					if objects >= 100000 {
						return ErrCapacity
					}
					if err = ctx.Err(); err != nil {
						return err
					}
					info, e := entry.Info()
					if e != nil {
						return e
					}
					used += info.Size()
				}
			}
			if e == io.EOF {
				break
			}
		}
		var fs syscall.Statfs_t
		if err = syscall.Fstatfs(int(directory.Fd()), &fs); err != nil {
			return err
		}
		if used+int64(len(data)) > s.quota || uint64(fs.Bavail)*uint64(fs.Bsize) < uint64(s.reserve)+uint64(len(data)) {
			return ErrCapacity
		}
		var key [32]byte
		if _, err = rand.Read(key[:]); err != nil {
			return err
		}
		out.Key = hex.EncodeToString(key[:])
		out.Size = int64(len(data))
		hash := sha256.Sum256(data)
		out.SHA256 = hex.EncodeToString(hash[:])
		tmp := out.Key + ".tmp"
		f, err := s.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		defer s.root.Remove(tmp)
		if _, err = f.Write(data); err == nil {
			err = f.Sync()
		}
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		if err = s.root.Rename(tmp, out.Key+".blob"); err != nil {
			return err
		}
		return directory.Sync()
	})
	return out, err
}

func (s *Store) Exists(object Object) bool {
	if !keyPattern.MatchString(object.Key) {
		return false
	}
	info, err := s.root.Lstat(object.Key + ".blob")
	return err == nil && info.Mode().IsRegular() && info.Size() == object.Size
}

// Verify before sending headers; original bytes must match the committed digest.
func (s *Store) Read(ctx context.Context, object Object) (*os.File, error) {
	return s.ReadLimit(ctx, object, MaxBytes)
}
func (s *Store) ReadLimit(ctx context.Context, object Object, limit int64) (*os.File, error) {
	if limit < 0 || limit > MaxRawBytes || object.Size > limit {
		return nil, ErrIntegrity
	}
	if !s.Exists(object) {
		return nil, os.ErrNotExist
	}
	f, err := s.root.Open(object.Key + ".blob")
	if err != nil {
		return nil, err
	}
	hash := sha256.New()
	var n int64
	buffer := make([]byte, 64<<10)
	for {
		if err = ctx.Err(); err != nil {
			break
		}
		var count int
		count, err = f.Read(buffer)
		n += int64(count)
		_, _ = hash.Write(buffer[:count])
		if n > limit {
			err = ErrIntegrity
			break
		}
		if err == io.EOF {
			err = nil
			break
		}
		if err != nil {
			break
		}
	}
	if err == nil && (n != object.Size || hex.EncodeToString(hash.Sum(nil)) != object.SHA256) {
		err = ErrIntegrity
	}
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func (s *Store) Delete(key string) error {
	if !keyPattern.MatchString(key) {
		return ErrIntegrity
	}
	err := s.root.Remove(key + ".blob")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Sweep old crash leftovers. The caller must check authoritative references.
func (s *Store) Sweep(ctx context.Context, referenced func(string) (bool, error)) error {
	return s.locked(ctx, func() error {
		dir, err := s.root.Open(".")
		if err != nil {
			return err
		}
		defer dir.Close()
		removed := 0
		for removed < 100 {
			entries, e := dir.ReadDir(128)
			if e != nil && e != io.EOF {
				return e
			}
			for _, entry := range entries {
				if err = ctx.Err(); err != nil {
					return err
				}
				name := entry.Name()
				key := strings.TrimSuffix(strings.TrimSuffix(name, ".blob"), ".tmp")
				if !keyPattern.MatchString(key) || name == key {
					continue
				}
				info, err := entry.Info()
				if err != nil {
					return err
				}
				if time.Since(info.ModTime()) < 24*time.Hour {
					continue
				}
				keep, err := referenced(key)
				if err != nil {
					return err
				}
				if !keep {
					if err = s.root.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
						return err
					}
					removed++
					if removed >= 100 {
						break
					}
				}
			}
			if e == io.EOF {
				break
			}
		}
		return nil
	})
}
