package mailfiles

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
)

const MaxRawBytes int64 = 128 << 20

var ErrInput = errors.New("raw source read failed")
var ErrTooLarge = errors.New("raw mail exceeds the configured limit")

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.r.Read(p)
	if err != nil && err != io.EOF {
		return n, fmt.Errorf("%w: %w", ErrInput, err)
	}
	return n, err
}

// Temporary files reserve quota before streaming. Remote reads do not hold the
// installation file lock, and no partially downloaded object is published.
func (s *Store) PutReader(ctx context.Context, r io.Reader, limit int64) (Object, error) {
	var out Object
	var f *os.File
	if limit < 1 || limit > MaxRawBytes {
		return out, ErrTooLarge
	}
	err := s.locked(ctx, func() error {
		dir, e := s.root.Open(".")
		if e != nil {
			return e
		}
		defer dir.Close()
		var used int64
		objects := 0
		for {
			entries, e := dir.ReadDir(256)
			if e != nil && e != io.EOF {
				return e
			}
			for _, entry := range entries {
				if strings.HasSuffix(entry.Name(), ".blob") || strings.HasSuffix(entry.Name(), ".tmp") {
					info, e := entry.Info()
					if e != nil {
						return e
					}
					used += info.Size()
					objects++
				}
			}
			if e == io.EOF {
				break
			}
			if e = ctx.Err(); e != nil {
				return e
			}
		}
		var fs syscall.Statfs_t
		if e = syscall.Fstatfs(int(dir.Fd()), &fs); e != nil {
			return e
		}
		if objects >= 99999 || used+limit > s.quota || uint64(fs.Bavail)*uint64(fs.Bsize) < uint64(s.reserve)+uint64(limit) {
			return ErrCapacity
		}
		var key [32]byte
		if _, e = rand.Read(key[:]); e != nil {
			return e
		}
		out.Key = hex.EncodeToString(key[:])
		f, e = s.root.OpenFile(out.Key+".tmp", os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return e
		}
		if e = f.Truncate(limit); e != nil {
			f.Close()
			s.root.Remove(out.Key + ".tmp")
			return e
		}
		e = syscall.Fallocate(int(f.Fd()), 0, 0, limit)
		if e != nil && !errors.Is(e, syscall.EOPNOTSUPP) && !errors.Is(e, syscall.ENOSYS) && !errors.Is(e, syscall.EINVAL) {
			f.Close()
			s.root.Remove(out.Key + ".tmp")
			return ErrCapacity
		}
		return nil
	})
	if err != nil {
		return Object{}, err
	}
	defer s.root.Remove(out.Key + ".tmp")
	defer f.Close()
	h := sha256.New()
	n, err := io.CopyBuffer(io.MultiWriter(f, h), io.LimitReader(contextReader{ctx, r}, limit+1), make([]byte, 64<<10))
	if n > limit {
		return Object{}, ErrTooLarge
	}
	if err != nil {
		return Object{}, err
	}
	if err = f.Truncate(n); err != nil {
		return Object{}, err
	}
	if err = f.Sync(); err != nil {
		return Object{}, err
	}
	if err = f.Close(); err != nil {
		return Object{}, err
	}
	out.Size, out.SHA256 = n, hex.EncodeToString(h.Sum(nil))
	err = s.locked(ctx, func() error {
		if e := s.root.Rename(out.Key+".tmp", out.Key+".blob"); e != nil {
			return e
		}
		d, e := s.root.Open(".")
		if e != nil {
			return e
		}
		defer d.Close()
		return d.Sync()
	})
	if err != nil {
		return Object{}, err
	}
	return out, nil
}
