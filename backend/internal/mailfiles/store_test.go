package mailfiles

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOriginalStoreIntegrityCapacityAndCleanup(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := Open(dir, MaxBytes, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, data := range [][]byte{{}, []byte{0, 255, 13, 10, 1}, []byte("ação")} {
		object, err := store.Put(ctx, data)
		if err != nil {
			t.Fatal(err)
		}
		f, err := store.Read(ctx, object)
		if err != nil {
			t.Fatal(err)
		}
		actual, err := io.ReadAll(f)
		f.Close()
		if err != nil || !bytes.Equal(data, actual) {
			t.Fatal("original payload changed", err)
		}
		if err = store.Delete(object.Key); err != nil {
			t.Fatal(err)
		}
	}
	object, err := store.Put(ctx, []byte("original"))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, object.Key+".blob"), []byte("modified"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Read(ctx, object); !errors.Is(err, ErrIntegrity) {
		t.Fatal("corrupt same-size object accepted", err)
	}
	if err = store.Delete(object.Key); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Read(ctx, Object{Key: "../outside"}); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unsafe key", err)
	}
	outside := filepath.Join(t.TempDir(), "outside")
	if err = os.WriteFile(outside, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("a", 64)
	if err = os.Symlink(outside, filepath.Join(dir, key+".blob")); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Read(ctx, Object{Key: key, Size: 7}); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("symlink accepted", err)
	}
	if err = os.Remove(filepath.Join(dir, key+".blob")); err != nil {
		t.Fatal(err)
	}
	large, err := store.Put(ctx, make([]byte, 16<<20))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Put(ctx, make([]byte, 10<<20)); !errors.Is(err, ErrCapacity) {
		t.Fatal("quota exceeded", err)
	}
	if !store.Exists(large) {
		t.Fatal("quota evicted original")
	}
	old := time.Now().Add(-25 * time.Hour)
	if err = os.Chtimes(filepath.Join(dir, large.Key+".blob"), old, old); err != nil {
		t.Fatal(err)
	}
	if err = store.Sweep(ctx, func(string) (bool, error) { return true, nil }); err != nil || !store.Exists(large) {
		t.Fatal("referenced original removed", err)
	}
	if err = store.Sweep(ctx, func(string) (bool, error) { return false, nil }); err != nil || store.Exists(large) {
		t.Fatal("orphan retained", err)
	}
	full, err := Open(t.TempDir(), MaxBytes, math.MaxInt64)
	if err != nil {
		t.Fatal(err)
	}
	defer full.Close()
	if _, err = full.Put(ctx, []byte("x")); !errors.Is(err, ErrCapacity) {
		t.Fatal("free-space reserve ignored", err)
	}
}
