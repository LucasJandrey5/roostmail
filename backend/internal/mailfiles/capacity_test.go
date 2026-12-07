package mailfiles

import (
	"context"
	"testing"
)

func TestCapacityAccountsForPrivateObjects(t *testing.T) {
	s, e := Open(t.TempDir(), 64<<20, 0)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	before, e := s.Capacity(context.Background())
	if e != nil || before.Quota != 64<<20 || before.Used != 0 {
		t.Fatal(before, e)
	}
	if _, e = s.Put(context.Background(), []byte("fixture")); e != nil {
		t.Fatal(e)
	}
	after, e := s.Capacity(context.Background())
	if e != nil || after.Used != 7 || after.Available > after.Quota-after.Used {
		t.Fatal(after, e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = s.Capacity(ctx); e == nil {
		t.Fatal("cancellation ignored")
	}
}
