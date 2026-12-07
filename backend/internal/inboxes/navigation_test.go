package inboxes

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"roostmail/backend/internal/auth"
)

func TestNavigationValidation(t *testing.T) {
	id := "40000000-0000-4000-8000-00000000000a"
	for _, in := range []NavigationInput{
		{}, {Items: []NavigationPreference{{id, "red"}}},
		{Items: []NavigationPreference{{"bad", "blue"}}},
		{Items: []NavigationPreference{{id, "blue"}, {strings.ToUpper(id), "green"}}},
		{Items: make([]NavigationPreference, 1001)},
	} {
		if validNavigation(in) {
			t.Fatalf("accepted invalid input: %#v", in)
		}
	}
	if !validNavigation(NavigationInput{Items: []NavigationPreference{}}) {
		t.Fatal("reset rejected")
	}
}

func TestPostgresNavigationIsolationPaginationAndRevocation(t *testing.T) {
	s, _ := integration(t)
	ctx := context.Background()
	admin, member := seedUser(t, s, "admin"), seedUser(t, s, "member")
	boxes := []Inbox{}
	for _, name := range []string{"Support", "Billing", "Operations"} {
		box, err := s.Create(ctx, admin, Input{ConnectionID: ptr(seedConnection(t, s, "hostinger")), Name: ptr(name), Address: ptr(strings.ToLower(name) + "@example.test")})
		if err != nil {
			t.Fatal(err)
		}
		boxes = append(boxes, box)
		if err := s.SetMember(ctx, admin, box.ID, member, ptr(false)); err != nil {
			t.Fatal(err)
		}
	}
	original, err := s.List(ctx, admin, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	a, b, c := original.Items[0], original.Items[1], original.Items[2]
	prefs := NavigationInput{Items: []NavigationPreference{{c.ID, "violet"}, {a.ID, "blue"}, {b.ID, "neutral"}}}
	if err := s.SaveNavigation(ctx, member, prefs); err != nil {
		t.Fatal(err)
	}
	first, err := s.List(ctx, member, "", 1)
	if err != nil || len(first.Items) != 1 || first.Items[0].ID != c.ID || first.Items[0].Color != "violet" || first.NextCursor != c.ID {
		t.Fatalf("first page: %+v %v", first, err)
	}
	second, err := s.List(ctx, member, first.NextCursor, 1)
	if err != nil || second.Items[0].ID != a.ID || second.Items[0].Color != "blue" {
		t.Fatalf("second page: %+v %v", second, err)
	}
	last, err := s.List(ctx, member, second.NextCursor, 1)
	if err != nil || last.Items[0].ID != b.ID || last.NextCursor != "" {
		t.Fatalf("last page: %+v %v", last, err)
	}
	unchanged, err := s.List(ctx, admin, "", 100)
	if err != nil || unchanged.Items[0].ID != a.ID || unchanged.Items[0].Color != "neutral" {
		t.Fatalf("preferences leaked: %+v %v", unchanged, err)
	}
	extra, err := s.Create(ctx, admin, Input{ConnectionID: ptr(seedConnection(t, s, "hostinger")), Name: ptr("New"), Address: ptr("new@example.test")})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetMember(ctx, admin, extra.ID, member, ptr(false)); err != nil {
		t.Fatal(err)
	}
	all, err := s.List(ctx, member, "", 100)
	if err != nil || all.Items[3].ID != extra.ID || all.Items[3].Color != "neutral" {
		t.Fatalf("new inbox not appended: %+v %v", all, err)
	}
	if err := s.SetMember(ctx, admin, c.ID, member, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveNavigation(ctx, member, prefs); err != ErrNotFound {
		t.Fatalf("revoked inbox accepted: %v", err)
	}
	all, err = s.List(ctx, member, "", 100)
	if err != nil || len(all.Items) != 3 || all.Items[0].ID != a.ID || all.Items[0].Color != "blue" {
		t.Fatalf("failed save was not atomic: %+v %v", all, err)
	}
	if err := s.SaveNavigation(ctx, member, NavigationInput{Items: []NavigationPreference{}}); err != nil {
		t.Fatal(err)
	}
	all, err = s.List(ctx, member, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	for i, box := range all.Items {
		if box.Color != "neutral" || (i > 0 && all.Items[i-1].ID >= box.ID) {
			t.Fatalf("reset: %+v", all)
		}
	}
}

func TestPostgresNavigationHTTPAuthority(t *testing.T) {
	s, cache := integration(t)
	ctx := context.Background()
	admin, member := seedUser(t, s, "admin"), seedUser(t, s, "member")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	prefix := "navigation-test:" + admin + ":"
	security, err := auth.New(ctx, s.db, cache, auth.Options{Origin: "http://workspace.test", Prefix: prefix, TOTPKey: make([]byte, 32)}, logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		keys, _ := cache.Keys(context.Background(), prefix+"*").Result()
		if len(keys) > 0 {
			_ = cache.Del(context.Background(), keys...).Err()
		}
	})
	mux := http.NewServeMux()
	security.Register(mux)
	New(s, security, logger).Register(mux)
	anonymous := &client{t: t, handler: mux, cookies: map[string]*http.Cookie{}}
	path := "/api/v1/inboxes/navigation"
	anonymous.request("PUT", path, `{"items":[]}`, 401, false)
	a, m := sessionClient(t, s, mux, admin), sessionClient(t, s, mux, member)
	a.request("PUT", path, `{"items":[]}`, 403, false)
	for _, body := range []string{`{}`, `{"items":null}`, `{"items":[],"user_id":"` + member + `"}`, `{"items":[]} {}`} {
		a.request("PUT", path, body, 400, true)
	}
	box, err := s.Create(ctx, admin, Input{ConnectionID: ptr(seedConnection(t, s, "hostinger")), Name: ptr("Support"), Address: ptr("support@example.test")})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(NavigationInput{Items: []NavigationPreference{{box.ID, "green"}}})
	m.request("PUT", path, string(data), 404, true)
	if err := s.SetMember(ctx, admin, box.ID, member, ptr(false)); err != nil {
		t.Fatal(err)
	}
	m.request("PUT", path, string(data), 204, true)
	secondSession := sessionClient(t, s, mux, member)
	response := secondSession.request("GET", "/api/v1/inboxes", "", 200, false)
	var page Page[Inbox]
	if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].Color != "green" {
		t.Fatalf("cross-session persistence: %+v", page)
	}
	a.request("PUT", path, `{"items":[]}`, 204, true)
	response = m.request("GET", "/api/v1/inboxes", "", 200, false)
	if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil || page.Items[0].Color != "green" {
		t.Fatal("another user reset member preferences")
	}
}

func TestPostgresNavigationRechecksAfterConcurrentRevocation(t *testing.T) {
	s, _ := integration(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	admin, member := seedUser(t, s, "admin"), seedUser(t, s, "member")
	box, err := s.Create(ctx, admin, Input{ConnectionID: ptr(seedConnection(t, s, "hostinger")), Name: ptr("Support"), Address: ptr("support@example.test")})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SetMember(ctx, admin, box.ID, member, ptr(false)); err != nil {
		t.Fatal(err)
	}
	locker, err := s.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer locker.Rollback(context.Background())
	if err = lockInbox(ctx, locker, box.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = locker.Exec(ctx, `DELETE FROM inbox_memberships WHERE inbox_id=$1::uuid AND user_id=$2::uuid`, box.ID, member); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		result <- s.SaveNavigation(ctx, member, NavigationInput{Items: []NavigationPreference{{box.ID, "blue"}}})
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var waiting bool
		err = s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE wait_event_type='Lock' AND query LIKE 'SELECT i.id%FOR SHARE OF i')`).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("navigation save did not wait for inbox authority lock")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err = locker.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err = <-result; err != ErrNotFound {
		t.Fatalf("stale membership snapshot accepted: %v", err)
	}
	var count int
	if err = s.db.QueryRow(ctx, `SELECT count(*) FROM inbox_navigation_preferences WHERE user_id=$1::uuid`, member).Scan(&count); err != nil || count != 0 {
		t.Fatalf("revoked preference persisted: %d %v", count, err)
	}
}
