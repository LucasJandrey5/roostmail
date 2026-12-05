package providers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"roostmail/backend/db"
	remote "roostmail/backend/internal/integrations/resend"
)

func TestCredentialEncryption(t *testing.T) {
	key := make([]byte, 32)
	cid := id()
	secret := "re_synthetic_secret"
	a, err := seal(key, cid, secret)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := seal(key, cid, secret)
	if string(a) == string(b) || strings.Contains(string(a), secret) {
		t.Fatal("nonce reuse or plaintext")
	}
	got, err := unseal(key, cid, a)
	if err != nil || got != secret {
		t.Fatal("roundtrip", err)
	}
	if upper, e := unseal(key, strings.ToUpper(cid), a); e != nil || upper != secret {
		t.Fatal("same UUID casing changed credential identity", e)
	}
	if _, err = unseal(key, id(), a); err == nil {
		t.Fatal("AAD not checked")
	}
	a[len(a)-1] ^= 1
	if _, err = unseal(key, cid, a); err == nil {
		t.Fatal("tamper accepted")
	}
	if _, err = unseal(key, cid, []byte{1}); err == nil {
		t.Fatal("truncation accepted")
	}
	if _, err = seal(nil, cid, secret); err == nil {
		t.Fatal("missing key accepted")
	}
}

type fakeTransport struct {
	mu          sync.Mutex
	domains     map[string]remote.Domain
	calls       []string
	createCalls int
}

func (f *fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	if r.Method != "GET" || r.URL.Host != "api.resend.com" {
		f.createCalls++
		return nil, errors.New("unexpected provider mutation")
	}
	var value any
	status := 200
	if r.URL.Path == "/domains" {
		domains := []remote.Domain{}
		for _, d := range f.domains {
			domains = append(domains, d)
		}
		value = remote.Page[remote.Domain]{Data: domains}
	} else if strings.HasPrefix(r.URL.Path, "/domains/") {
		var ok bool
		value, ok = f.domains[strings.TrimPrefix(r.URL.Path, "/domains/")]
		if !ok {
			status = 404
		}
	} else {
		return nil, errors.New("unexpected provider route")
	}
	body, _ := json.Marshal(value)
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
}
func fixture(t *testing.T) (*Service, *fakeTransport, string) {
	t.Helper()
	url := os.Getenv("PROVIDER_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("PROVIDER_TEST_DATABASE_URL is required")
	}
	ctx := context.Background()
	root, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	schema := "provider_test_" + strings.ReplaceAll(id(), "-", "")
	if _, err = root.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, err := root.Exec(context.Background(), `DROP SCHEMA `+schema+` CASCADE`)
		root.Close()
		if err != nil {
			t.Error(err)
		}
	})
	cfg, _ := pgxpool.ParseConfig(url)
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	sqlDB := stdlib.OpenDB(*cfg.ConnConfig)
	t.Cleanup(func() { _ = sqlDB.Close() })
	migrations, e := fs.Sub(db.Migrations, "migrations")
	if e != nil {
		t.Fatal(e)
	}
	migrator, e := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations, goose.WithDisableGlobalRegistry(true))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = migrator.Up(ctx); e != nil {
		t.Fatal(e)
	}
	f := &fakeTransport{domains: map[string]remote.Domain{}}
	client := remote.NewWithTransport(f, nil)
	s := &Service{db: pool, key: make([]byte, 32), resendSender: client, validators: map[Provider]connectionValidator{Resend: client}}
	actor := seed(t, s, "admin")
	return s, f, actor
}
func seed(t *testing.T, s *Service, role string) string {
	t.Helper()
	var user string
	err := s.db.QueryRow(context.Background(), `INSERT INTO users(id,name,email,password_hash,role) VALUES(gen_random_uuid(),'Fixture',gen_random_uuid()::text||'@example.test','not-used',$1) RETURNING id::text`, role).Scan(&user)
	if err != nil {
		t.Fatal(err)
	}
	return user
}

func save(t *testing.T, s *Service, actor, key string) Connection {
	t.Helper()
	c, e := s.SaveConnection(context.Background(), actor, "", Resend, "Test connection", key)
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func domainFixture(f *fakeTransport) remote.Domain {
	d := remote.Domain{ID: id(), Name: "example.test", Region: "sa-east-1", Status: "verified", Capabilities: remote.Capabilities{Sending: "enabled"}}
	f.domains[d.ID] = d
	return d
}

func TestPostgresConnectionsAndSecretLifecycle(t *testing.T) {
	s, f, actor := fixture(t)
	ctx := context.Background()
	member := seed(t, s, "member")
	if _, e := s.SaveConnection(ctx, member, "", Resend, "Denied", "re_synthetic_key"); !errors.Is(e, errCode("forbidden")) || len(f.calls) != 0 {
		t.Fatal("member reached provider", e)
	}
	if _, e := s.SaveConnection(ctx, actor, "", Hostinger, "Pending", "synthetic_hostinger_key"); !errors.Is(e, errCode("provider_not_implemented")) || len(f.calls) != 0 {
		t.Fatal("unimplemented provider accepted", e)
	}
	c := save(t, s, actor, "re_synthetic_key")
	var encrypted []byte
	if e := s.db.QueryRow(ctx, `SELECT credential FROM provider_connections WHERE id=$1::uuid`, c.ID).Scan(&encrypted); e != nil || strings.Contains(string(encrypted), "re_synthetic_key") {
		t.Fatal("plaintext", e)
	}
	calls := len(f.calls)
	if _, e := s.SaveConnection(ctx, actor, c.ID, Resend, "Renamed", ""); e != nil || len(f.calls) != calls {
		t.Fatal("rename performed provider work", e)
	}
	if _, e := s.SaveConnection(ctx, actor, c.ID, Hostinger, "Changed", "other"); !errors.Is(e, errCode("provider_invalid_input")) {
		t.Fatal("provider changed", e)
	}
	if _, e := s.SaveConnection(ctx, actor, c.ID, Resend, "Replaced", "re_replacement_key"); e != nil {
		t.Fatal(e)
	}
	if _, e := RotateMasterKey(ctx, s.db, []byte(strings.Repeat("x", 32)), []byte(strings.Repeat("n", 32))); e == nil {
		t.Fatal("wrong old key accepted")
	}
	if key, _, e := s.credential(ctx, c.ID); e != nil || key != "re_replacement_key" {
		t.Fatal("failed rotation changed credentials", e)
	}
	nextKey := []byte(strings.Repeat("n", 32))
	count, e := RotateMasterKey(ctx, s.db, s.key, nextKey)
	if e != nil || count != 1 {
		t.Fatal("rotation", count, e)
	}
	s.key = nextKey
	key, gen, e := s.credential(ctx, c.ID)
	if e != nil || key != "re_replacement_key" || gen != 2 {
		t.Fatal("wrong credential/generation", e)
	}
	if e = s.Disconnect(ctx, actor, c.ID); e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.credential(ctx, c.ID); !errors.Is(e, errCode("provider_disconnected")) {
		t.Fatal("disconnected credential usable", e)
	}
	var countSources int
	if e = s.db.QueryRow(ctx, `SELECT count(*) FROM mail_sources`).Scan(&countSources); e != nil || countSources != 0 {
		t.Fatal("credential save fabricated a mailbox", e)
	}
}
func TestPostgresIndependentMailboxIdentityAndPermissions(t *testing.T) {
	s, f, actor := fixture(t)
	ctx := context.Background()
	cid := id()
	key := "hostinger_synthetic_key"
	encrypted, e := seal(s.key, cid, key)
	if e != nil {
		t.Fatal(e)
	}
	_, e = s.db.Exec(ctx, `INSERT INTO provider_connections(id,provider,name,credential,fingerprint) VALUES($1::uuid,'hostinger','Independent',$2,$3)`, cid, encrypted, fingerprint(key))
	if e != nil {
		t.Fatal(e)
	}
	reader := seed(t, s, "member")
	var inbox string
	if e = s.db.QueryRow(ctx, `INSERT INTO inboxes(name) VALUES('Existing') RETURNING id::text`).Scan(&inbox); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec(ctx, `INSERT INTO inbox_addresses(inbox_id,address) VALUES($1::uuid,'support@example.test')`, inbox); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec(ctx, `INSERT INTO inbox_memberships(inbox_id,user_id) VALUES($1::uuid,$2::uuid)`, inbox, reader); e != nil {
		t.Fatal(e)
	}
	box := Mailbox{RemoteID: "mailbox-resource-1", Name: "Support", Address: "SUPPORT@example.test"}
	if _, e = s.LinkMailbox(ctx, reader, cid, 1, box); !errors.Is(e, errCode("forbidden")) {
		t.Fatal("member linked", e)
	}
	results := make(chan Binding, 2)
	errs := make(chan error, 2)
	for range 2 {
		go func() { b, e := s.LinkMailbox(ctx, actor, cid, 1, box); results <- b; errs <- e }()
	}
	first, second := <-results, <-results
	if e = <-errs; e != nil {
		t.Fatal(e)
	}
	if e = <-errs; e != nil {
		t.Fatal(e)
	}
	if first.InboxID != inbox || second.SourceID != first.SourceID {
		t.Fatal("duplicate source or local inbox", first, second)
	}
	var retained bool
	if e = s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM inbox_memberships WHERE inbox_id=$1::uuid AND user_id=$2::uuid AND NOT can_send)`, inbox, reader).Scan(&retained); e != nil || !retained {
		t.Fatal("membership changed", e)
	}
	if len(f.calls) != 0 {
		t.Fatal("Hostinger needed Resend")
	}
	other := save(t, s, actor, "re_other_provider_key")
	if _, e = s.LinkMailbox(ctx, actor, other.ID, 1, box); !errors.Is(e, errCode("provider_conflict")) {
		t.Fatal("address stolen", e)
	}
	box.Address = "other@example.test"
	linked, e := s.LinkMailbox(ctx, actor, other.ID, 1, box)
	if e != nil || linked.InboxID == inbox {
		t.Fatal("remote IDs must be connection scoped", e)
	}
	if _, e = s.db.Exec(ctx, `UPDATE mail_sources SET provider='resend' WHERE id=$1::uuid`, first.SourceID); e == nil {
		t.Fatal("cross-provider source accepted")
	}
	if _, e = s.db.Exec(ctx, `UPDATE inbox_addresses SET address='changed@example.test' WHERE inbox_id=$1::uuid`, inbox); e == nil {
		t.Fatal("bound address drifted")
	}
	if e = s.Disconnect(ctx, actor, cid); e != nil {
		t.Fatal(e)
	}
	if _, e = s.LinkMailbox(ctx, actor, cid, 1, box); !errors.Is(e, errCode("provider_connection_changed")) {
		t.Fatal("stale discovery survived disconnect", e)
	}
	if _, _, e = s.credential(ctx, other.ID); e != nil {
		t.Fatal("disconnect affected another connection", e)
	}
}
