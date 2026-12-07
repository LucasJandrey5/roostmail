package mail

import (
	"context"
	"errors"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

func drainSearch(t *testing.T, f *fixture) {
	t.Helper()
	for i := 0; i < 100; i++ {
		worked, e := f.s.ProcessSearchOne(context.Background())
		must(t, e)
		if !worked {
			return
		}
	}
	t.Fatal("search queue did not drain")
}
func TestSearchParsingAndDistance(t *testing.T) {
	for _, q := range []string{`"unclosed`, `one "two`, strings.Repeat("a", 257), `a b c d e f g h i`} {
		in := SearchInput{Query: q}
		if _, e := parseSearch(&in); !errors.Is(e, errInvalid) {
			t.Fatalf("accepted %q", q)
		}
	}
	for _, pair := range [][2]string{{"contrto", "contrato"}, {"contrtao", "contrato"}, {"xontrato", "contrato"}} {
		if searchDistance(pair[0], pair[1], 1) != 1 {
			t.Fatal(pair)
		}
	}
	text, e := visibleSearchText(`<p>Orçamento &amp; cobrança</p><script>hidden</script><style>hidden</style>`)
	must(t, e)
	if strings.Contains(text, "hidden") || !strings.Contains(text, "&") {
		t.Fatal(text)
	}
}
func TestPostgresSearchMatchingAndLifecycle(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	s := f.s
	first := msg(time.Now().UTC().Add(-time.Hour), "inbound")
	first.Subject = ptr("Cobrança do contrato")
	first.Text = ptr("Orçamento fornecedor INV-12345 ana+tag@example.test " + strings.Repeat("palavra ", 300) + "finalização")
	thread := newID()
	f.put(t, thread, first)
	newer := msg(time.Now().UTC(), "inbound")
	newer.Subject = ptr("Unrelated reply")
	newer.Text = ptr("Nothing relevant")
	f.put(t, thread, newer)
	q := func(query string) SearchPage {
		t.Helper()
		page, e := s.Search(ctx, f.reader, f.src.InboxID, SearchInput{Query: query}, "", 20)
		must(t, e)
		return page
	}
	if p := q("cobranca"); p.Pending != 2 || len(p.Items) != 0 {
		t.Fatalf("pending %+v", p)
	}
	drainSearch(t, f)
	for _, query := range []string{"cobranca", "COBRANÇA", "cobranc\u0327a", "orcamento", "contrto fornecedor", "contrtao", "xontrato", `"orcamento fornecedor"`, "orcamento finalizacao", "INV-12345", "ana+tag@example.test"} {
		p := q(query)
		if len(p.Items) != 1 {
			t.Errorf("%q: %+v", query, p)
		} else if p.Items[0].Subject == nil || *p.Items[0].Subject != *first.Subject {
			t.Fatal("latest reply replaced match")
		}
	}
	for _, query := range []string{"INV-12346", "missing fornecedor", `"fornecedor finalizacao"`} {
		if p := q(query); len(p.Items) != 0 {
			t.Errorf("false match %q: %+v", query, p)
		}
	}
	first.Text = ptr("Updated payload")
	first.Subject = ptr("Replacement")
	f.put(t, thread, first)
	if p := q("cobranca"); len(p.Items) != 0 || p.Pending != 1 {
		t.Fatal("stale projection exposed", p)
	}
	drainSearch(t, f)
	if p := q("cobranca"); len(p.Items) != 0 {
		t.Fatal("old match retained")
	}
	exec(t, s, `DELETE FROM inbox_memberships WHERE user_id=$1::uuid`, f.reader)
	if _, e := s.Search(ctx, f.reader, f.src.InboxID, SearchInput{Query: "replacement"}, "", 20); !errors.Is(e, errNotFound) {
		t.Fatal("revocation", e)
	}
	exec(t, s, `UPDATE inboxes SET active=false WHERE id=$1::uuid`, f.src.InboxID)
	p, e := s.Search(ctx, f.admin, f.src.InboxID, SearchInput{Query: "replacement"}, "", 20)
	must(t, e)
	if len(p.Items) != 1 {
		t.Fatal("admin inactive history")
	}
}
func TestPostgresSearchPaginationAndFilters(t *testing.T) {
	f := setup(t)
	s := f.s
	ctx := context.Background()
	for i := 0; i < 4; i++ {
		m := msg(time.Now().Add(time.Duration(i)*time.Second), "inbound")
		m.Text = ptr("contract supplier")
		f.put(t, newID(), m)
	}
	drainSearch(t, f)
	in := SearchInput{Query: "contract", Unread: true}
	p, e := s.Search(ctx, f.reader, f.src.InboxID, in, "", 2)
	must(t, e)
	if len(p.Items) != 2 || p.NextCursor == "" {
		t.Fatal(p)
	}
	next, e := s.Search(ctx, f.reader, f.src.InboxID, in, p.NextCursor, 2)
	must(t, e)
	if len(next.Items) != 2 || next.Items[0].MessageID == p.Items[0].MessageID {
		t.Fatal(next)
	}
	other := in
	other.Query = "supplier"
	if _, e = s.Search(ctx, f.reader, f.src.InboxID, other, p.NextCursor, 2); !errors.Is(e, errCursor) {
		t.Fatal("query cursor scope", e)
	}
	_, e = s.Read(ctx, f.reader, f.src.InboxID, p.Items[0].Thread.ID, ReadInput{IsRead: searchBool(true), ExpectedVersion: "0", MessageIDs: []string{p.Items[0].MessageID}})
	must(t, e)
	if _, e = s.Search(ctx, f.reader, f.src.InboxID, in, p.NextCursor, 2); !errors.Is(e, errStale) {
		t.Fatal("read cursor", e)
	}
	p, e = s.Search(ctx, f.reader, f.src.InboxID, SearchInput{From: "sender@example.test", Sort: "newest"}, "", 2)
	must(t, e)
	if len(p.Items) != 2 {
		t.Fatal(p)
	}
}

func searchBool(v bool) *bool { return &v }

func TestPostgresSearchAnchorAndSameMessage(t *testing.T) {
	f := setup(t)
	s := f.s
	ctx := context.Background()
	thread := newID()
	at := time.Now().UTC().Add(-time.Hour)
	for i := 0; i < 15; i++ {
		m := msg(at.Add(time.Duration(i)*time.Minute), "inbound")
		m.Text = ptr("ordinary text")
		if i == 12 {
			m.Text = ptr("Target orçamento")
			m.From = ptr("special@example.test")
		}
		f.put(t, thread, m)
	}
	drainSearch(t, f)
	page, e := s.Search(ctx, f.reader, f.src.InboxID, SearchInput{Query: "orcamento"}, "", 20)
	must(t, e)
	if len(page.Items) != 1 {
		t.Fatal(page)
	}
	hit := page.Items[0]
	messages, e := s.Messages(ctx, f.reader, f.src.InboxID, hit.Thread.ID, "", 2, MessageSelection{Anchor: hit.MessageID})
	must(t, e)
	if len(messages.Items) != 2 || messages.Items[0].ID != hit.MessageID || messages.PreviousCursor == "" || messages.NextCursor == "" {
		t.Fatal(messages)
	}
	earlier, e := s.Messages(ctx, f.reader, f.src.InboxID, hit.Thread.ID, messages.PreviousCursor, 2)
	must(t, e)
	if len(earlier.Items) != 2 || !earlier.Items[1].OccurredAt.Before(messages.Items[0].OccurredAt) || earlier.SnapshotToken != messages.SnapshotToken {
		t.Fatal(earlier)
	}
	later, e := s.Messages(ctx, f.reader, f.src.InboxID, hit.Thread.ID, messages.NextCursor, 2)
	must(t, e)
	if len(later.Items) != 1 {
		t.Fatal(later)
	}
	wrong, e := s.Search(ctx, f.reader, f.src.InboxID, SearchInput{Query: "orcamento", From: "sender@example.test"}, "", 20)
	must(t, e)
	if len(wrong.Items) != 0 {
		t.Fatal("cross-message filter")
	}
	if _, e = s.Messages(ctx, f.reader, f.src.InboxID, hit.Thread.ID, "", 2, MessageSelection{Anchor: newID()}); !errors.Is(e, errNotFound) {
		t.Fatal("foreign anchor", e)
	}
	var read int
	must(t, s.db.QueryRow(ctx, `SELECT count(*) FROM mail_shared_reads`).Scan(&read))
	if read != 0 {
		t.Fatal("query marked read")
	}
}

// Opt-in synthetic retrieval workload. It builds projections directly so this
// measures retrieval, not ingestion/backfill throughput or representative recall.
func TestPostgresSearchWorkload(t *testing.T) {
	if os.Getenv("MAIL_SEARCH_WORKLOAD") != "100000" {
		t.Skip("MAIL_SEARCH_WORKLOAD=100000 is required")
	}
	f := setup(t)
	s := f.s
	ctx := context.Background()
	tx, e := s.db.Begin(ctx)
	must(t, e)
	defer tx.Rollback(ctx)
	_, e = tx.Exec(ctx, `CREATE TEMP TABLE search_fixture_ids AS SELECT n,gen_random_uuid() AS tid,gen_random_uuid() AS mid FROM generate_series(1,100000) n`)
	must(t, e)
	_, e = tx.Exec(ctx, `INSERT INTO mail_threads(id,inbox_id,source_id,remote_thread_id,last_activity_at,folder,message_count,subject)
 SELECT tid,$1::uuid,$2::uuid,tid::text,now()-n*interval '1 minute','inbox',1,'Contract' FROM search_fixture_ids`, f.src.InboxID, f.src.ID)
	must(t, e)
	_, e = tx.Exec(ctx, `ALTER TABLE mail_messages DISABLE TRIGGER mail_search_enqueue`)
	must(t, e)
	_, e = tx.Exec(ctx, `INSERT INTO mail_messages(id,inbox_id,source_id,thread_id,remote_message_id,ingest_sequence,occurred_at,direction,metadata,text_body)
 SELECT mid,$1::uuid,$2::uuid,tid,mid::text,n,now()-n*interval '1 minute','inbound','{"subject":"Contract","from":"supplier@example.test"}',CASE WHEN n%100=0 THEN 'orchard contract supplier' ELSE 'contract supplier' END FROM search_fixture_ids`, f.src.InboxID, f.src.ID)
	must(t, e)
	_, e = tx.Exec(ctx, `ALTER TABLE mail_messages ENABLE TRIGGER mail_search_enqueue`)
	must(t, e)
	_, e = tx.Exec(ctx, `INSERT INTO mail_search_documents(message_id,inbox_id,thread_id,revision,senders,recipients) SELECT id,inbox_id,thread_id,search_revision,ARRAY['supplier@example.test'],ARRAY['support@example.test'] FROM mail_messages`)
	must(t, e)
	_, e = tx.Exec(ctx, `INSERT INTO mail_search_chunks(message_id,inbox_id,ordinal,field,body,vector,literals) SELECT id,inbox_id,0,3,text_body,to_tsvector('simple',text_body),'{}'::text[] FROM mail_messages`)
	must(t, e)
	_, e = tx.Exec(ctx, `INSERT INTO mail_search_membership SELECT c.message_id,c.inbox_id,unnest(tsvector_to_array(vector)),c.field,c.ordinal,m.occurred_at FROM mail_search_chunks c JOIN mail_messages m ON m.id=c.message_id`)
	must(t, e)
	_, e = tx.Exec(ctx, `INSERT INTO mail_search_terms SELECT $1::uuid,term,count(*) FROM mail_search_membership GROUP BY term`, f.src.InboxID)
	must(t, e)
	must(t, tx.Commit(ctx))
	exec(t, s, `ANALYZE mail_messages; ANALYZE mail_threads; ANALYZE mail_search_documents; ANALYZE mail_search_chunks; ANALYZE mail_search_terms; ANALYZE mail_search_membership`)
	for _, query := range []string{"orchard", "orchrad", "contract"} {
		for _, clients := range []int{1, 5, 10} {
			var wg sync.WaitGroup
			var mu sync.Mutex
			times := []time.Duration{}
			failures := 0
			for i := 0; i < clients; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for n := 0; n < 3; n++ {
						started := time.Now()
						_, e := s.Search(ctx, f.reader, f.src.InboxID, SearchInput{Query: query}, "", 20)
						duration := time.Since(started)
						mu.Lock()
						times = append(times, duration)
						if e != nil {
							failures++
						}
						mu.Unlock()
					}
				}()
			}
			wg.Wait()
			sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
			t.Logf("query=%s clients=%d p50=%s p95=%s failures=%d/%d", query, clients, times[len(times)/2], times[min(len(times)-1, len(times)*95/100)], failures, len(times))
		}
	}
	rows, e := s.db.Query(ctx, `EXPLAIN (ANALYZE,BUFFERS) SELECT message_id FROM mail_search_chunks WHERE inbox_id=$1::uuid AND vector @@ 'orchard'::tsquery`, f.src.InboxID)
	must(t, e)
	defer rows.Close()
	for rows.Next() {
		var line string
		must(t, rows.Scan(&line))
		t.Log(line)
	}
	must(t, rows.Err())
}

func TestPostgresSearchLargeBodyAndChunkPhrases(t *testing.T) {
	f := setup(t)
	s := f.s
	ctx := context.Background()
	m := msg(time.Now(), "inbound")
	m.HTML = nil
	m.Subject = ptr("Large fixture")
	m.Text = ptr("opening " + strings.Repeat("ordinary ", 930000) + " closing marker")
	f.put(t, newID(), m)
	started := time.Now()
	drainSearch(t, f)
	t.Logf("large-body indexing: %s, %d bytes", time.Since(started), len(*m.Text))
	p, e := s.Search(ctx, f.reader, f.src.InboxID, SearchInput{Query: "opening closing"}, "", 20)
	must(t, e)
	if len(p.Items) != 1 {
		t.Fatal("cross-chunk terms", p)
	}
	m2 := msg(time.Now(), "inbound")
	m2.HTML = nil
	m2.Subject = ptr("Boundary fixture")
	m2.Text = ptr(strings.Repeat("filler ", 255) + "boundary phrase end")
	f.put(t, newID(), m2)
	drainSearch(t, f)
	p, e = s.Search(ctx, f.reader, f.src.InboxID, SearchInput{Query: `"boundary phrase"`}, "", 20)
	must(t, e)
	if len(p.Items) != 1 {
		t.Fatal("boundary phrase", p)
	}
	m3 := msg(time.Now(), "inbound")
	m3.Subject = ptr("separate")
	m3.From = ptr("fields <fields@example.test>")
	m3.Text = ptr("separate ordinary")
	f.put(t, newID(), m3)
	drainSearch(t, f)
	p, e = s.Search(ctx, f.reader, f.src.InboxID, SearchInput{Query: `"separate fields"`}, "", 20)
	must(t, e)
	if len(p.Items) != 0 {
		t.Fatal("cross-field phrase", p)
	}
}

func TestPostgresSearchFastPathMatchesCompleteOrdering(t *testing.T) {
	f := setup(t)
	s := f.s
	ctx := context.Background()
	for i := 0; i < 6; i++ {
		thread := newID()
		for j := 0; j < 2; j++ {
			m := msg(time.Now().Add(time.Duration(i*10+j)*time.Second), "inbound")
			m.Subject = ptr("contractor")
			m.Text = ptr("contract")
			if i%2 == 0 {
				m.Subject = ptr("contract")
			}
			f.put(t, thread, m)
		}
	}
	drainSearch(t, f)
	in := SearchInput{Query: "contract"}
	complete, e := s.Search(ctx, f.reader, f.src.InboxID, in, "", 2)
	must(t, e)
	exec(t, s, `UPDATE mail_search_terms SET documents=1000 WHERE term='contract'`)
	fast, e := s.Search(ctx, f.reader, f.src.InboxID, in, "", 2)
	must(t, e)
	if len(fast.Items) != 2 || fast.Items[0].MessageID != complete.Items[0].MessageID || fast.Items[1].MessageID != complete.Items[1].MessageID {
		t.Fatal("fast ordering differs", fast, complete)
	}
	next, e := s.Search(ctx, f.reader, f.src.InboxID, in, fast.NextCursor, 2)
	must(t, e)
	for _, a := range next.Items {
		for _, b := range fast.Items {
			if a.Thread.ID == b.Thread.ID {
				t.Fatal("duplicated thread")
			}
		}
	}
	// Restore actual frequency so subsequent indexing retains its invariant.
	exec(t, s, `UPDATE mail_search_terms SET documents=(SELECT count(*) FROM mail_search_membership WHERE term='contract') WHERE term='contract'`)
}

func TestPostgresSearchPartialFieldsAndRecovery(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	thread := newID()
	m := msg(time.Now().UTC(), "inbound")
	m.Subject = ptr("Recoverable invoice")
	m.Text = ptr("beforegap " + strings.Repeat("z", 2256) + " aftergap supportedbody")
	f.put(t, thread, m)
	drainSearch(t, f)
	query := func(text string) SearchPage {
		t.Helper()
		p, e := f.s.Search(ctx, f.reader, f.src.InboxID, SearchInput{Query: text}, "", 20)
		must(t, e)
		return p
	}
	for _, text := range []string{"recoverable", "supportedbody", "beforegap aftergap"} {
		p := query(text)
		if len(p.Items) != 1 || p.Partial != 1 || p.Failed != 1 {
			t.Fatalf("partial field unavailable %s: %+v", text, p)
		}
	}
	if p := query(`"beforegap aftergap"`); len(p.Items) != 0 {
		t.Fatal("phrase bridged unsupported token")
	}
	var reason string
	must(t, f.s.db.QueryRow(ctx, `SELECT error_code FROM mail_search_pending WHERE inbox_id=$1::uuid`, f.src.InboxID).Scan(&reason))
	if reason != "search_content_partial" {
		t.Fatal(reason)
	}
	m.Text = ptr("beforegap aftergap supportedbody")
	f.put(t, thread, m)
	drainSearch(t, f)
	if p := query(`"beforegap aftergap"`); len(p.Items) != 1 || p.Partial != 0 || p.Pending != 0 {
		t.Fatal("partial projection did not recover", p)
	}
	// An unsupported subject must not suppress a separately supported body.
	m.Subject = ptr(strings.Repeat("x", 1100))
	m.Text = ptr("independentbody")
	f.put(t, thread, m)
	drainSearch(t, f)
	if p := query("independentbody"); len(p.Items) != 1 || p.Partial != 1 {
		t.Fatal("unsupported subject hid body", p)
	}
	exec(t, f.s, `DELETE FROM inbox_memberships WHERE user_id=$1::uuid`, f.reader)
	if _, e := f.s.Search(ctx, f.reader, f.src.InboxID, SearchInput{Query: "independentbody"}, "", 20); !errors.Is(e, errNotFound) {
		t.Fatal("partial projection leaked after revocation", e)
	}
}

func TestPostgresSearchUnavailableContentIndexesEnvelope(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	m := msg(time.Now(), "inbound")
	m.Subject = ptr("Visible envelope")
	m.Text = nil
	m.HTML = nil
	m.ContentError = "mail_content_invalid"
	f.put(t, newID(), m)
	drainSearch(t, f)
	p, e := f.s.Search(ctx, f.reader, f.src.InboxID, SearchInput{Query: "visible"}, "", 20)
	must(t, e)
	if len(p.Items) != 1 || p.Partial != 1 {
		t.Fatal("unavailable body hid envelope", p)
	}
	// Changing only availability must requeue coverage, even with an empty body.
	exec(t, f.s, `UPDATE mail_messages SET content_state='available' WHERE inbox_id=$1::uuid`, f.src.InboxID)
	drainSearch(t, f)
	p, e = f.s.Search(ctx, f.reader, f.src.InboxID, SearchInput{Query: "visible"}, "", 20)
	must(t, e)
	if len(p.Items) != 1 || p.Partial != 0 || p.Pending != 0 {
		t.Fatal("availability transition did not recover", p)
	}
}
