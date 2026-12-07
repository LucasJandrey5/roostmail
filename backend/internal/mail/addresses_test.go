package mail

import (
	"context"
	"encoding/base64"
	"mime"
	"strings"
	"testing"
	"time"

	mimeMail "github.com/emersion/go-message/mail"
)

func TestMIMEAddressesStayReadable(t *testing.T) {
	for _, name := range []string{"DSX Unoesc – Extensão", `João, "Support"`, `Suporte \\ São Paulo`, "日本語サポート", "João\u00a0Silva", "Team\u202fSupport", "A😀"} {
		for _, encoding := range []mime.WordEncoder{mime.QEncoding, mime.BEncoding} {
			t.Run(name+string(encoding), func(t *testing.T) {
				word := encoding.Encode("utf-8", name)
				if encoding == mime.QEncoding {
					// Q-encoded address phrases must also escape RFC 5322 specials.
					word = strings.NewReplacer(",", "=2C", `"`, "=22", `\`, "=5C").Replace(word)
				}
				encoded := word + " <sender@example.test>"
				raw := "From: " + encoded + "\r\nTo: " + encoded + "\r\nCc: " + encoded + "\r\nBcc: " + encoded + "\r\nReply-To: " + encoded + "\r\nSubject: Re:\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nHello"
				_, message, err := ParseMIME([]byte(raw), time.Now(), "inbox")
				must(t, err)
				for _, value := range []string{*message.From, message.To[0], message.CC[0], message.BCC[0], message.ReplyTo[0]} {
					if strings.Contains(value, "=?") {
						t.Fatalf("address is not readable: %q", value)
					}
					parsed, err := mimeMail.ParseAddress(value)
					must(t, err)
					if parsed.Name != name || parsed.Address != "sender@example.test" {
						t.Fatalf("address changed: %+v", parsed)
					}
				}
				if *message.Subject != "Re:" {
					t.Fatal("literal reply subject changed")
				}
			})
		}
	}
}

func TestReadableLegacyAddresses(t *testing.T) {
	for _, input := range []string{
		"=?utf-8?q?Jo=C3=A3o?= <sender@example.test>",
		"=?iso-8859-1?q?Jo=E3o?= <sender@example.test>",
	} {
		got := readableAddresses(input)
		if got != `"João" <sender@example.test>` {
			t.Fatalf("got %q", got)
		}
		if readableAddresses(got) != got {
			t.Fatal("read normalization is not stable")
		}
	}
	for _, input := range []string{"plain@example.test", "=?unknown?q?bad?= <sender@example.test>", "=?utf-8?q?unfinished", ""} {
		if readableAddresses(input) != input {
			t.Fatalf("fallback changed %q", input)
		}
	}
	if readableAddress(nil) != nil {
		t.Fatal("missing address changed")
	}
}

func TestMixedEncodedAddressNames(t *testing.T) {
	const mixed = "=?UTF-8?B?TGF2w61uaWE=?= Guimaraes (Asaas)"
	const want = `"Lavínia Guimaraes (Asaas)" <support@example.test>`
	for _, input := range []string{
		`"` + mixed + `" <support@example.test>`,
		"=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(mixed)) + "?= <support@example.test>",
		`"=?utf-8?Q?Lav=C3=ADnia?= Guimaraes (Asaas)" <support@example.test>`,
	} {
		t.Run(input, func(t *testing.T) {
			if got := readableAddresses(input); got != want {
				t.Fatalf("mixed name remained encoded: got %q, want %q", got, want)
			}
			raw := "From: " + input + "\r\nTo: " + input + "\r\nSubject: Hello\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nHello"
			_, message, err := ParseMIME([]byte(raw), time.Now(), "inbox")
			must(t, err)
			if *message.From != want || message.To[0] != want {
				t.Fatalf("ingestion retained mixed encoding: from=%q to=%q", *message.From, message.To[0])
			}
		})
	}
}

func TestPostgresLegacyAddressPresentation(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	encoded := `"=?UTF-8?B?TGF2w61uaWE=?= Guimaraes (Asaas)" <sender@example.test>`
	m := msg(time.Now().Add(-time.Hour), "inbound")
	m.From = &encoded
	m.To, m.CC, m.BCC, m.ReplyTo = []string{encoded}, []string{encoded}, []string{encoded}, []string{encoded}
	for range 3 {
		m.ID = newID()
		f.addThread(m)
	}
	f.importAll(t)
	threads, err := f.s.Threads(ctx, f.reader, f.src.InboxID, "inbox", "", 10)
	must(t, err)
	want := `"Lavínia Guimaraes (Asaas)" <sender@example.test>`
	if len(threads.Items) != 3 || *threads.Items[0].LatestSender != want {
		t.Fatalf("legacy list sender: %+v", threads.Items)
	}
	page, err := f.s.Messages(ctx, f.reader, f.src.InboxID, threads.Items[0].ID, "", 10)
	must(t, err)
	got := page.Items[0]
	for _, value := range []string{*got.From, got.To[0], got.CC[0], got.BCC[0], got.ReplyTo[0]} {
		if value != want {
			t.Fatalf("legacy reader address: %q", value)
		}
	}
	if got.IsRead {
		t.Fatal("presentation changed personal reading state")
	}
	var stored string
	must(t, f.s.db.QueryRow(ctx, `SELECT metadata->>'from' FROM mail_messages WHERE id=$1::uuid`, got.ID).Scan(&stored))
	if stored != encoded {
		t.Fatal("read normalization rewrote stored metadata")
	}
	drainSearch(t, f)
	byName, err := f.s.Search(ctx, f.reader, f.src.InboxID, SearchInput{Query: "lavinia"}, "", 10)
	must(t, err)
	if len(byName.Items) != 3 {
		t.Fatalf("decoded names are not searchable: %+v", byName)
	}
	// Cover both the bounded exact-first-page path and the ranked search path.
	for _, limit := range []int{1, 10} {
		results, err := f.s.Search(ctx, f.reader, f.src.InboxID, SearchInput{Query: "preview"}, "", limit)
		must(t, err)
		if len(results.Items) != min(limit, 3) {
			t.Fatalf("missing legacy search results: %+v", results)
		}
		for _, hit := range results.Items {
			if *hit.Sender != want || *hit.Thread.LatestSender != want {
				t.Fatal("search exposed encoded sender")
			}
		}
	}
}

func TestPostgresAddressSearchMigrationReplay(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	_, err := f.goose.DownTo(ctx, 15)
	must(t, err)
	m := msg(time.Now().Add(-time.Hour), "inbound")
	m.From = ptr(`"=?UTF-8?B?TGF2w61uaWE=?= Guimaraes" <sender@example.test>`)
	f.addThread(m)
	ordinary := msg(time.Now().Add(-time.Hour), "inbound")
	f.addThread(ordinary)
	f.importAll(t)
	// Seed a completed pre-16 projection; the current indexer requires the
	// additive coverage columns installed by migration 32.
	exec(t, f.s, `INSERT INTO mail_search_documents(message_id,inbox_id,thread_id,revision,senders,recipients) SELECT id,inbox_id,thread_id,search_revision,ARRAY[]::text[],ARRAY[]::text[] FROM mail_messages`)
	exec(t, f.s, `DELETE FROM mail_search_pending`)
	_, err = f.goose.Up(ctx)
	must(t, err)
	_, err = f.goose.Up(ctx)
	must(t, err)
	var pending, changed int
	must(t, f.s.db.QueryRow(ctx, `SELECT count(*) FROM mail_search_pending`).Scan(&pending))
	must(t, f.s.db.QueryRow(ctx, `SELECT count(*) FROM mail_messages WHERE search_revision>1`).Scan(&changed))
	if pending != 1 || changed != 1 {
		t.Fatalf("replay included unaffected messages or ran twice: pending=%d changed=%d", pending, changed)
	}
	drainSearch(t, f)
	results, err := f.s.Search(ctx, f.reader, f.src.InboxID, SearchInput{Query: "lavinia"}, "", 10)
	must(t, err)
	if len(results.Items) != 1 {
		t.Fatal("replayed encoded name did not become searchable")
	}
}
