package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	host "roostmail/backend/internal/integrations/hostinger"
)

const richFixture = `{"version":1,"doc":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"<Hello & café>","marks":[{"type":"bold"},{"type":"italic"},{"type":"underline"}]},{"type":"hardBreak"},{"type":"text","text":"Link","marks":[{"type":"link","attrs":{"href":"https://example.test/?a=1&b=2","target":null,"rel":"noopener noreferrer","class":null,"title":null}}]}]},{"type":"orderedList","attrs":{"start":3,"type":null},"content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"First"}]},{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"Nested"}]}]}]}]}]}]}}`
const richPlain = "<Hello & café>\nLink\n\n3. First\n  - Nested"
const richHTML = `<p><u><em><strong>&lt;Hello &amp; café&gt;</strong></em></u><br><a href="https://example.test/?a=1&amp;b=2" rel="noopener noreferrer">Link</a></p><ol start="3"><li><p>First</p><ul><li><p>Nested</p></li></ul></li></ol>`

func TestRichBodyRenderingAndCanonicalRetry(t *testing.T) {
	canonical, text, html, e := renderRichBody(json.RawMessage(richFixture))
	must(t, e)
	if text != richPlain || html != richHTML {
		t.Fatalf("rendered text=%q html=%s", text, html)
	}
	var reordered map[string]any
	must(t, json.Unmarshal(canonical, &reordered))
	raw, e := json.MarshalIndent(reordered, "", "  ")
	must(t, e)
	again, _, _, e := renderRichBody(raw)
	must(t, e)
	if string(again) != string(canonical) {
		t.Fatal("canonical rendering depends on input key order/whitespace")
	}
	for _, raw := range []json.RawMessage{nil, json.RawMessage("null")} {
		c, p, h, e := renderRichBody(raw)
		must(t, e)
		if c != nil || p != "" || h != "" {
			t.Fatal("legacy plain body changed")
		}
	}
}
func TestRichBodyRejectsUntrustedStructureAndAttributes(t *testing.T) {
	wrap := func(node string) string { return `{"version":1,"doc":{"type":"doc","content":[` + node + `]}}` }
	paragraph := func(mark string) string {
		return wrap(`{"type":"paragraph","content":[{"type":"text","text":"unsafe","marks":[` + mark + `]}]}`)
	}
	for name, input := range map[string]string{
		"unknown version":        strings.Replace(richFixture, `"version":1`, `"version":2`, 1),
		"client HTML":            strings.Replace(richFixture, `"version":1`, `"version":1,"html":"<script>"`, 1),
		"image":                  wrap(`{"type":"image","attrs":{"src":"https://example.test/track"}}`),
		"script node":            wrap(`{"type":"script","text":"alert(1)"}`),
		"bad nesting":            wrap(`{"type":"paragraph","content":[{"type":"paragraph"}]}`),
		"empty root":             `{"version":1,"doc":{"type":"doc"}}`,
		"list without paragraph": wrap(`{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"bulletList"}]}]}`),
		"unsupported mark":       paragraph(`{"type":"code"}`),
		"duplicate mark":         paragraph(`{"type":"bold"},{"type":"bold"}`),
		"style":                  wrap(`{"type":"paragraph","attrs":{"style":"color:red"}}`),
		"event attribute":        paragraph(`{"type":"link","attrs":{"href":"https://example.test","onclick":"alert(1)"}}`),
		"link target":            paragraph(`{"type":"link","attrs":{"href":"https://example.test","target":"_blank"}}`),
		"invalid numbering":      wrap(`{"type":"orderedList","attrs":{"start":-1},"content":[{"type":"listItem","content":[{"type":"paragraph"}]}]}`),
		"NUL":                    wrap(`{"type":"paragraph","content":[{"type":"text","text":"\u0000"}]}`),
		"trailing JSON":          richFixture + `{}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, _, e := renderRichBody([]byte(input)); !errors.Is(e, errInvalid) {
				t.Fatal("accepted", e)
			}
		})
	}
	for _, link := range []string{"javascript:alert(1)", "data:text/html,test", "//example.test", "/relative", "https:", "https://user:pass@example.test", "https://example.test/\nscript", "mailto:a@example.test?subject=a%0d%0aBcc:x", " https://example.test", "https://example.test/a b"} {
		if richLink(link) {
			t.Fatalf("unsafe link accepted %q", link)
		}
	}
	for _, link := range []string{"https://example.test/a?x=%20", "http://example.test", "mailto:a@example.test?subject=Hello"} {
		if !richLink(link) {
			t.Fatalf("safe link refused %q", link)
		}
	}
}
func TestRichBodyBounds(t *testing.T) {
	for _, size := range []int{48 << 10, (48 << 10) + 1} {
		doc := richDocument{Version: 1, Doc: richNode{Type: "doc", Content: []richNode{{Type: "paragraph", Content: []richNode{{Type: "text", Text: strings.Repeat("x", size)}}}}}}
		raw, e := json.Marshal(doc)
		must(t, e)
		_, text, _, e := renderRichBody(raw)
		if size == 48<<10 {
			must(t, e)
			if len(text) != size {
				t.Fatal("boundary text")
			}
		} else if !errors.Is(e, errInvalid) {
			t.Fatal("text bound", e)
		}
	}
	nodes := make([]richNode, 2048)
	for i := range nodes {
		nodes[i] = richNode{Type: "paragraph"}
	}
	raw, e := json.Marshal(richDocument{Version: 1, Doc: richNode{Type: "doc", Content: nodes}})
	must(t, e)
	if _, _, _, e = renderRichBody(raw); !errors.Is(e, errInvalid) {
		t.Fatal("node bound", e)
	}
	node := richNode{Type: "paragraph"}
	for range 7 {
		node = richNode{Type: "bulletList", Content: []richNode{{Type: "listItem", Content: []richNode{{Type: "paragraph"}, node}}}}
	}
	raw, e = json.Marshal(richDocument{Version: 1, Doc: richNode{Type: "doc", Content: []richNode{node}}})
	must(t, e)
	if _, _, _, e = renderRichBody(raw); !errors.Is(e, errInvalid) {
		t.Fatal("nesting bound", e)
	}
	if _, _, _, e = renderRichBody(json.RawMessage(strings.Repeat(" ", richBodyLimit+1))); !errors.Is(e, errInvalid) {
		t.Fatal("JSON bound", e)
	}
}

func TestRichBodyGeneratedHTMLBound(t *testing.T) {
	nodes := make([]richNode, 1000)
	for i := range nodes {
		nodes[i] = richNode{Type: "text", Text: strings.Repeat("&", 49), Marks: []richMark{{Type: "bold"}, {Type: "italic"}, {Type: "underline"}}}
	}
	doc := richDocument{Version: 1, Doc: richNode{Type: "doc", Content: []richNode{{Type: "paragraph", Content: nodes}}}}
	var raw bytes.Buffer
	encoder := json.NewEncoder(&raw)
	encoder.SetEscapeHTML(false)
	must(t, encoder.Encode(doc))
	if raw.Len() > richBodyLimit {
		t.Fatal("fixture exceeds document bound")
	}
	if _, _, _, e := renderRichBody(raw.Bytes()); !errors.Is(e, errInvalid) {
		t.Fatal("escaped HTML bound", e)
	}
}

func TestPostgresRichDraftPersistenceSubmissionAndDiscard(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	inbox := f.src.InboxID
	id := newID()
	exec(t, f.s, `INSERT INTO hostinger_mailboxes(source_id) VALUES($1::uuid)`, f.src.ID)
	input := draftInput("0", richPlain)
	input.BodyDocument = json.RawMessage(richFixture)
	first, e := f.s.SaveDraft(ctx, f.admin, inbox, id, input)
	must(t, e)
	loaded, e := f.s.Draft(ctx, f.admin, inbox, id)
	must(t, e)
	if !sameDraftContent(first.DraftContent, loaded.DraftContent) {
		t.Fatal("lost rich document")
	}
	retry, e := f.s.SaveDraft(ctx, f.admin, inbox, id, input)
	must(t, e)
	if retry.Version != "1" {
		t.Fatal("retry increased revision")
	}
	changed := input
	changed.BodyDocument = json.RawMessage(strings.Replace(richFixture, `{"type":"bold"},`, ``, 1))
	if _, e = f.s.SaveDraft(ctx, f.admin, inbox, id, changed); !errors.Is(e, errConflict) {
		t.Fatal("changed formatting under immutable mutation", e)
	}
	legacyUpdate := input
	legacyUpdate.BodyDocument = nil
	legacyUpdate.Version = "1"
	legacyUpdate.MutationID = newID()
	if _, e = f.s.SaveDraft(ctx, f.admin, inbox, id, legacyUpdate); !errors.Is(e, errConflict) {
		t.Fatal("old client removed rich formatting", e)
	}
	wrong := input
	wrong.Body = "tampered text"
	wrong.MutationID = newID()
	if _, e = f.s.SaveDraft(ctx, f.admin, inbox, newID(), wrong); !errors.Is(e, errInvalid) {
		t.Fatal("mismatched text", e)
	}
	submitted, e := f.s.SendDraft(ctx, f.admin, inbox, id, "1")
	must(t, e)
	var raw []byte
	must(t, f.s.db.QueryRow(ctx, `SELECT payload FROM mail_outgoing WHERE id=$1::uuid`, submitted.Outgoing.ID).Scan(&raw))
	var payload host.Send
	must(t, json.Unmarshal(raw, &payload))
	if payload.HTML != richHTML || payload.Text != richPlain {
		t.Fatal("outgoing rich payload", payload)
	}
	second, e := f.s.SendDraft(ctx, f.admin, inbox, id, "1")
	must(t, e)
	if second.Outgoing.ID != submitted.Outgoing.ID {
		t.Fatal("duplicate rich send")
	}
	emptyID := newID()
	empty := draftInput("0", "")
	empty.BodyDocument = json.RawMessage(`{"version":1,"doc":{"type":"doc","content":[{"type":"paragraph"}]}}`)
	_, e = f.s.SaveDraft(ctx, f.admin, inbox, emptyID, empty)
	must(t, e)
	if _, e = f.s.SendDraft(ctx, f.admin, inbox, emptyID, "1"); !errors.Is(e, errInvalid) {
		t.Fatal("empty rich body sent", e)
	}
	plainID := newID()
	plain := draftInput("0", "Legacy <text>")
	_, e = f.s.SaveDraft(ctx, f.admin, inbox, plainID, plain)
	must(t, e)
	p, e := f.s.SendDraft(ctx, f.admin, inbox, plainID, "1")
	must(t, e)
	must(t, f.s.db.QueryRow(ctx, `SELECT payload FROM mail_outgoing WHERE id=$1::uuid`, p.Outgoing.ID).Scan(&raw))
	must(t, json.Unmarshal(raw, &payload))
	// Decode to a fresh value: missing legacy html must not retain the prior value.
	payload = host.Send{}
	must(t, json.Unmarshal(raw, &payload))
	if payload.HTML != "" || payload.Text != plain.Body {
		t.Fatal("legacy send changed")
	}
	discardID := newID()
	_, e = f.s.SaveDraft(ctx, f.admin, inbox, discardID, input)
	must(t, e)
	must(t, f.s.DiscardDraft(ctx, f.admin, inbox, discardID, "1"))
	var erased bool
	must(t, f.s.db.QueryRow(ctx, `SELECT body='' AND body_document IS NULL FROM mail_drafts WHERE id=$1::uuid`, discardID).Scan(&erased))
	if !erased {
		t.Fatal("discard retained rich content")
	}
}

func TestPostgresRichDraftNearDocumentLimitReloadAndRetry(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	inbox := f.src.InboxID
	content := make([]richNode, 120)
	href, _ := json.Marshal("https://example.test/" + strings.Repeat("x", 2010))
	for i := range content {
		content[i] = richNode{Type: "text", Text: "x", Marks: []richMark{{Type: "link", Attrs: map[string]json.RawMessage{"href": href}}}}
	}
	document := richDocument{Version: 1, Doc: richNode{Type: "doc", Content: []richNode{{Type: "paragraph", Content: content}}}}
	raw, e := json.Marshal(document)
	must(t, e)
	remaining := richBodyLimit - 128 - len(raw)
	if remaining < 1 || remaining > 48<<10 {
		t.Fatal("unexpected boundary fixture", remaining)
	}
	document.Doc.Content[0].Content[0].Text += strings.Repeat("x", remaining)
	raw, e = json.Marshal(document)
	must(t, e)
	_, text, _, e := renderRichBody(raw)
	must(t, e)
	input := draftInput("0", text)
	input.BodyDocument = raw
	id := newID()
	_, e = f.s.SaveDraft(ctx, f.admin, inbox, id, input)
	must(t, e)
	var storedBytes int
	must(t, f.s.db.QueryRow(ctx, `SELECT octet_length(body_document::text) FROM mail_drafts WHERE id=$1::uuid`, id).Scan(&storedBytes))
	if storedBytes <= richBodyLimit {
		t.Fatal("fixture did not exceed wire bound in JSONB presentation", storedBytes)
	}
	loaded, e := f.s.Draft(ctx, f.admin, inbox, id)
	must(t, e)
	_, _, _, e = renderRichBody(loaded.BodyDocument)
	must(t, e)
	retry, e := f.s.SaveDraft(ctx, f.admin, inbox, id, input)
	must(t, e)
	if retry.Version != "1" {
		t.Fatal("near-bound retry mutated draft")
	}
	exec(t, f.s, `INSERT INTO hostinger_mailboxes(source_id) VALUES($1::uuid)`, f.src.ID)
	_, e = f.s.SendDraft(ctx, f.admin, inbox, id, "1")
	must(t, e)
}
