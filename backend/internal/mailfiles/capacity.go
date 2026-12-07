package mailfiles

import (
	"context"
	"io"
	"strings"
	"syscall"
)

type Capacity struct {
	Quota     int64 `json:"quota_bytes"`
	Used      int64 `json:"used_bytes"`
	Available int64 `json:"available_bytes"`
}

// Capacity counts private originals, attachments and temporary reservations.
// Available is the smaller of configured quota and free space above reserve.
func (s *Store) Capacity(ctx context.Context) (Capacity, error) {
	out := Capacity{Quota: s.quota}
	err := s.locked(ctx, func() error {
		dir, e := s.root.Open(".")
		if e != nil {
			return e
		}
		defer dir.Close()
		for {
			if e = ctx.Err(); e != nil {
				return e
			}
			entries, err := dir.ReadDir(256)
			if err != nil && err != io.EOF {
				return err
			}
			for _, entry := range entries {
				if strings.HasSuffix(entry.Name(), ".blob") || strings.HasSuffix(entry.Name(), ".tmp") {
					info, e := entry.Info()
					if e != nil {
						return e
					}
					out.Used += info.Size()
				}
			}
			if err == io.EOF {
				break
			}
		}
		var fs syscall.Statfs_t
		if e = syscall.Fstatfs(int(dir.Fd()), &fs); e != nil {
			return e
		}
		free := min(uint64(fs.Bavail)*uint64(fs.Bsize), uint64(1<<63-1))
		out.Available = max(int64(0), min(s.quota-out.Used, int64(free)-s.reserve))
		return nil
	})
	return out, err
}
