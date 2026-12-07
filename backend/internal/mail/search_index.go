package mail

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"golang.org/x/net/html"
)

// Projection version 1 uses bounded overlapping fields; no sender HTML is rendered.
const searchGeneration = "postgres-v1"

type searchChunk struct {
	Ordinal  int      `json:"ordinal"`
	Field    int      `json:"field"`
	Body     string   `json:"body"`
	Words    string   `json:"words"`
	Literals []string `json:"literals"`
}
type wordSpan struct{ start, end int }

func wordSpans(s string) []wordSpan {
	var out []wordSpan
	start := -1
	for i, r := range s {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) {
			if start < 0 {
				start = i
			}
		} else if start >= 0 {
			out = append(out, wordSpan{start, i})
			start = -1
		}
	}
	if start >= 0 {
		out = append(out, wordSpan{start, len(s)})
	}
	return out
}
func literalWords(s string) []string {
	out := []string{}
	for _, w := range strings.FieldsFunc(s, func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || strings.ContainsRune("@._+%-/", r))
	}) {
		if strings.ContainsAny(w, "@._+%-/") && len(w) <= 1024 {
			out = append(out, strings.ToLower(w))
		}
	}
	return out
}
func visibleSearchText(s string) (string, error) {
	z := html.NewTokenizer(strings.NewReader(s))
	var b strings.Builder
	hidden := 0
	for {
		switch z.Next() {
		case html.ErrorToken:
			if z.Err() == io.EOF {
				return b.String(), nil
			}
			return "", z.Err()
		case html.StartTagToken:
			name, _ := z.TagName()
			tag := string(name)
			if tag == "script" || tag == "style" || tag == "template" {
				hidden++
			}
			if hidden == 0 {
				b.WriteByte(' ')
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			tag := string(name)
			if (tag == "script" || tag == "style" || tag == "template") && hidden > 0 {
				hidden--
			}
			if hidden == 0 {
				b.WriteByte(' ')
			}
		case html.TextToken:
			if hidden == 0 {
				b.Write(z.Text())
			}
		}
	}
}
func makeSearchChunks(fields []string) ([]searchChunk, error) {
	out := []searchChunk{}
	for field, text := range fields {
		spans := wordSpans(text)
		for start := 0; start < len(spans); {
			end := start
			words := []string{}
			for end < len(spans) && end-start < 256 {
				span := spans[end]
				if span.end-span.start > 1024 {
					return nil, code("search_content_unsupported")
				}
				if end > start && span.end-spans[start].start > 8192 {
					break
				}
				words = append(words, text[span.start:span.end])
				end++
			}
			// Keep punctuation immediately around words for literal address/code matching.
			lo := spans[start].start
			hi := spans[end-1].end
			for lo > 0 && text[lo-1] != ' ' && text[lo-1] != '\n' && lo > spans[start].start-8 {
				lo--
			}
			for hi < len(text) && text[hi] != ' ' && text[hi] != '\n' && hi < spans[end-1].end+8 {
				hi++
			}
			for lo > 0 && !utf8.RuneStart(text[lo]) {
				lo--
			}
			for hi < len(text) && !utf8.RuneStart(text[hi]) {
				hi++
			}
			body := text[lo:hi]
			out = append(out, searchChunk{len(out), field, body, strings.Join(words, " "), literalWords(body)})
			if end == len(spans) {
				break
			}
			start = max(start+1, end-7)
		}
	}
	return out, nil
}

// Unsupported words split phrase boundaries; supported segments remain searchable.
func supportedSearchChunks(text string) ([]searchChunk, bool) {
	out := []searchChunk{}
	partial := false
	start := 0
	appendSegment := func(segment string) { parts, _ := makeSearchChunks([]string{segment}); out = append(out, parts...) }
	for _, span := range wordSpans(text) {
		if span.end-span.start > 1024 {
			partial = true
			appendSegment(text[start:span.start])
			start = span.end
		}
	}
	appendSegment(text[start:])
	return out, partial
}

func searchAddresses(values []string) []string {
	out := []string{}
	for _, v := range values {
		if list, e := mail.ParseAddressList(v); e == nil {
			for _, a := range list {
				out = append(out, strings.ToLower(a.Address))
			}
		}
	}
	return out
}
func textValue(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

// ProcessSearchOne leases work without holding ingestion locks during extraction.
// Publishing follows ingestion's inbox-before-message lock order and fences revisions.
func (s *Service) ProcessSearchOne(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var id, inbox, token string
	var revision int64
	e := s.db.QueryRow(ctx, `UPDATE mail_search_pending SET token=gen_random_uuid(),due_at=now()+interval '1 minute'
 WHERE message_id=(SELECT message_id FROM mail_search_pending WHERE due_at<=now() ORDER BY due_at,message_id FOR UPDATE SKIP LOCKED LIMIT 1)
 RETURNING message_id::text,inbox_id::text,revision,token::text`).Scan(&id, &inbox, &revision, &token)
	if errors.Is(e, pgx.ErrNoRows) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	e = s.indexSearchMessage(ctx, id, inbox, token, revision)
	if e != nil {
		retryCtx, c := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer c()
		_, _ = s.db.Exec(retryCtx, `UPDATE mail_search_pending SET due_at=now()+interval '30 seconds',failed=true,error_code='search_index_failed' WHERE message_id=$1::uuid AND token=$2::uuid`, id, token)
	}
	return true, e
}
func (s *Service) indexSearchMessage(ctx context.Context, id, inbox, token string, revision int64) error {
	var envelope []byte
	var body, htmlBody *string
	var thread, contentState string
	var filenames []string
	e := s.db.QueryRow(ctx, `SELECT thread_id::text,metadata,text_body,html_body,content_state,
 ARRAY(SELECT COALESCE(filename,'') FROM mail_attachments WHERE message_id=m.id ORDER BY id)
 FROM mail_messages m WHERE id=$1::uuid AND search_revision=$2`, id, revision).Scan(&thread, &envelope, &body, &htmlBody, &contentState, &filenames)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	var env Envelope
	if e = json.Unmarshal(envelope, &env); e != nil {
		return e
	}
	env.readableAddresses()
	coverage, reason := "complete", ""
	if contentState != "available" {
		coverage, reason = "partial", "mail_content_unavailable"
	}
	content := textValue(body)
	if strings.TrimSpace(content) == "" && htmlBody != nil {
		content, e = visibleSearchText(*htmlBody)
		if e != nil {
			content = ""
			coverage, reason = "partial", "search_content_partial"
		}
	}
	if contentState != "available" {
		content = ""
	}
	names := []string{textValue(env.From)}
	names = append(names, env.To...)
	names = append(names, env.CC...)
	names = append(names, env.BCC...)
	names = append(names, env.ReplyTo...)
	chunks := []searchChunk{}
	for field, values := range [][]string{{textValue(env.Subject)}, names, filenames, {content}} {
		for _, value := range values {
			parts, partial := supportedSearchChunks(value)
			if partial {
				coverage = "partial"
				if reason == "" {
					reason = "search_content_partial"
				}
			}
			for _, part := range parts {
				part.Field = field
				part.Ordinal = len(chunks)
				chunks = append(chunks, part)
			}
		}
	}
	senders := searchAddresses([]string{textValue(env.From)})
	recipients := searchAddresses(append(append(append([]string{}, env.To...), env.CC...), env.BCC...))
	tx, e := s.db.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT 1 FROM mail_inbox_state WHERE inbox_id=$1::uuid FOR UPDATE`, inbox); e != nil {
		return e
	}
	var valid bool
	e = tx.QueryRow(ctx, `SELECT true FROM mail_messages m JOIN mail_search_pending p ON p.message_id=m.id
 WHERE m.id=$1::uuid AND m.search_revision=$2 AND p.token=$3::uuid AND p.revision=$2 FOR SHARE OF m FOR UPDATE OF p`, id, revision, token).Scan(&valid)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	// Deleting the old projection updates its vocabulary reference counts atomically.
	if _, e = tx.Exec(ctx, `DELETE FROM mail_search_documents WHERE message_id=$1::uuid`, id); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO mail_search_documents(message_id,inbox_id,thread_id,revision,senders,recipients,coverage,error_code) VALUES($1::uuid,$2::uuid,$3::uuid,$4,$5,$6,$7,$8)`, id, inbox, thread, revision, senders, recipients, coverage, reason); e != nil {
		return e
	}
	for start := 0; start < len(chunks); start += 64 {
		data, e := json.Marshal(chunks[start:min(start+64, len(chunks))])
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO mail_search_chunks(message_id,inbox_id,ordinal,field,body,vector,literals)
 SELECT $1::uuid,$2::uuid,c.ordinal,c.field,c.body,to_tsvector('simple',mail_search_normalize(c.words)),c.literals
 FROM jsonb_to_recordset($3::jsonb) AS c(ordinal int,field int,body text,words text,literals text[])`, id, inbox, data)
		if e != nil {
			return e
		}
	}
	_, e = tx.Exec(ctx, `INSERT INTO mail_search_membership(message_id,inbox_id,term,field,ordinal,occurred_at)
 SELECT DISTINCT ON (c.message_id,term) c.message_id,c.inbox_id,term,c.field,c.ordinal,m.occurred_at
 FROM mail_search_chunks c JOIN mail_messages m ON m.id=c.message_id CROSS JOIN LATERAL unnest(tsvector_to_array(c.vector)) term
 WHERE c.message_id=$1::uuid ORDER BY c.message_id,term,c.field,c.ordinal`, id)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO mail_search_terms(inbox_id,term,documents)
 SELECT $2::uuid,term,1 FROM mail_search_membership WHERE message_id=$1::uuid ORDER BY term
 ON CONFLICT(inbox_id,term) DO UPDATE SET documents=mail_search_terms.documents+1`, id, inbox)
	if e != nil {
		return e
	}
	if coverage == "partial" {
		_, e = tx.Exec(ctx, `UPDATE mail_search_pending SET failed=true,error_code=$3,due_at=now()+interval '1 day',token=NULL WHERE message_id=$1::uuid AND token=$2::uuid`, id, token, reason)
	} else {
		_, e = tx.Exec(ctx, `DELETE FROM mail_search_pending WHERE message_id=$1::uuid AND token=$2::uuid`, id, token)
	}
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE mail_inbox_state SET search_revision=search_revision+1 WHERE inbox_id=$1::uuid`, inbox)
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}
