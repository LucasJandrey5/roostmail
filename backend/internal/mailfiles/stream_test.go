package mailfiles

import (
	"context"
	"errors"
	"io"
	"os"
	"runtime"
	"testing"
	"time"
)

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) { clear(p); return len(p), nil }

type interruptedReader struct{}

func (interruptedReader) Read(p []byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestRawStreamBoundsIntegrityAndAllocation(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, 128<<20, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	object, err := s.PutReader(ctx, io.LimitReader(zeroReader{}, 26<<20), 64<<20)
	if err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	if after.TotalAlloc-before.TotalAlloc > 2<<20 {
		t.Fatalf("stream buffered the original: allocated %d", after.TotalAlloc-before.TotalAlloc)
	}
	if _, err = s.Read(ctx, object); !errors.Is(err, ErrIntegrity) {
		t.Fatal("attachment read silently enlarged", err)
	}
	f, err := s.ReadLimit(ctx, object, MaxRawBytes)
	if err != nil {
		t.Fatal(err)
	}
	n, err := io.Copy(io.Discard, f)
	f.Close()
	if err != nil || n != 26<<20 {
		t.Fatal("raw integrity", n, err)
	}
	if _, err = s.PutReader(ctx, io.LimitReader(zeroReader{}, (64<<20)+1), 64<<20); !errors.Is(err, ErrTooLarge) {
		t.Fatal("raw cap", err)
	}
	if _, err = s.PutReader(ctx, interruptedReader{}, 64<<20); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal("interrupted read", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != object.Key+".blob" && e.Name() != ".lock" {
			t.Fatal("unfinished object published", e.Name())
		}
	}
	if err = os.Truncate(dir+"/"+object.Key+".blob", 1); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ReadLimit(ctx, object, MaxRawBytes); err == nil {
		t.Fatal("truncated raw accepted")
	}
}

type blockedReader struct {
	started chan struct{}
	release chan struct{}
	once    bool
}

func (r *blockedReader) Read(p []byte) (int, error) {
	if r.once {
		return 0, io.EOF
	}
	r.once = true
	close(r.started)
	<-r.release
	p[0] = 42
	return 1, nil
}

func TestRawReservationDoesNotHoldLockAcrossRemoteReads(t *testing.T) {
	s, err := Open(t.TempDir(), 128<<20, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r := &blockedReader{started: make(chan struct{}), release: make(chan struct{})}
	done := make(chan error, 1)
	go func() { _, e := s.PutReader(context.Background(), r, 64<<20); done <- e }()
	<-r.started
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err = s.Put(ctx, []byte("foreground")); err != nil {
		close(r.release)
		t.Fatal("foreground blocked", err)
	}
	if _, err = s.PutReader(ctx, zeroReader{}, 64<<20); !errors.Is(err, ErrCapacity) {
		close(r.release)
		t.Fatal("concurrent reservation escaped quota", err)
	}
	close(r.release)
	if err = <-done; err != nil {
		t.Fatal(err)
	}
}
