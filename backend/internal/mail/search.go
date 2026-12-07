package mail

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/mail"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

var searchCountParameter = regexp.MustCompile(`\$[0-9]+`)

type SearchInput struct {
	Query       string     `json:"q"`
	From        string     `json:"from"`
	To          string     `json:"to"`
	Folder      string     `json:"folder"`
	After       *time.Time `json:"after,omitempty"`
	Before      *time.Time `json:"before,omitempty"`
	Unread      bool       `json:"unread"`
	Attachments bool       `json:"attachments"`
	Sort        string     `json:"sort"`
}
type SearchHit struct {
	IsFavorite bool      `json:"is_favorite"`
	Thread     Thread    `json:"thread"`
	MessageID  string    `json:"message_id"`
	Subject    *string   `json:"subject"`
	Sender     *string   `json:"sender"`
	OccurredAt time.Time `json:"occurred_at"`
	Excerpt    string    `json:"excerpt"`
	Match      string    `json:"match"`
}
type SearchPage struct {
	Partial      int64       `json:"partial_messages"`
	TotalThreads int64       `json:"total_threads"`
	Items        []SearchHit `json:"items"`
	NextCursor   string      `json:"next_cursor,omitempty"`
	HistoryState string      `json:"history_state"`
	Pending      int64       `json:"pending_messages"`
	Failed       int64       `json:"failed_messages"`
	Backend      string      `json:"backend"`
}
type searchWord struct {
	text            string
	phrase, literal bool
}
type searchAlternative struct {
	Group      int    `json:"group_id"`
	Expression string `json:"expression"`
	Literal    string `json:"literal"`
	Cost       int    `json:"cost"`
}

func parseSearch(in *SearchInput) ([]searchWord, error) {
	in.Query = strings.TrimSpace(in.Query)
	in.From = strings.TrimSpace(in.From)
	in.To = strings.TrimSpace(in.To)
	if !utf8.ValidString(in.Query) || utf8.RuneCountInString(in.Query) > 256 {
		return nil, errInvalid
	}
	if in.Sort == "" {
		in.Sort = "relevance"
	}
	if in.Sort != "relevance" && in.Sort != "newest" {
		return nil, errInvalid
	}
	if in.Folder != "" && !viewOK(in.Folder) {
		return nil, errInvalid
	}
	for _, v := range []*string{&in.From, &in.To} {
		if *v != "" {
			a, e := mail.ParseAddress(*v)
			if e != nil || len(a.Address) > 254 {
				return nil, errInvalid
			}
			*v = strings.ToLower(a.Address)
		}
	}
	if in.After != nil && in.Before != nil && !in.After.Before(*in.Before) {
		return nil, errInvalid
	}
	words := []searchWord{}
	count := 0
	q := in.Query
	for len(q) > 0 {
		q = strings.TrimSpace(q)
		if q == "" {
			break
		}
		phrase := q[0] == '"'
		var raw string
		if phrase {
			end := strings.IndexByte(q[1:], '"')
			if end < 0 {
				return nil, errInvalid
			}
			raw = q[1 : end+1]
			q = q[end+2:]
		} else {
			end := strings.IndexFunc(q, unicode.IsSpace)
			if end < 0 {
				end = len(q)
			}
			raw = q[:end]
			q = q[end:]
			if strings.Contains(raw, "\"") {
				return nil, errInvalid
			}
		}
		spans := wordSpans(raw)
		if len(spans) == 0 {
			return nil, errInvalid
		}
		count += len(spans)
		if count > 8 {
			return nil, errInvalid
		}
		literal := !phrase && strings.ContainsAny(raw, "@._+%-/")
		if literal {
			words = append(words, searchWord{strings.ToLower(raw), false, true})
			continue
		}
		parts := []string{}
		for _, p := range spans {
			parts = append(parts, raw[p.start:p.end])
		}
		if phrase {
			words = append(words, searchWord{strings.Join(parts, " "), true, false})
		} else {
			for _, p := range parts {
				words = append(words, searchWord{p, false, false})
			}
		}
	}
	if len(words) == 0 && in.From == "" && in.To == "" && in.After == nil && in.Before == nil && !in.Unread && !in.Attachments && in.Folder == "" {
		return nil, errInvalid
	}
	return words, nil
}

// Bounded optimal-string-alignment distance includes a single adjacent swap.
func searchDistance(a, b string, maxDistance int) int {
	x, y := []rune(a), []rune(b)
	if len(x)-len(y) > maxDistance || len(y)-len(x) > maxDistance {
		return maxDistance + 1
	}
	prev2 := make([]int, len(y)+1)
	prev := make([]int, len(y)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(x); i++ {
		cur := make([]int, len(y)+1)
		cur[0] = i
		for j := 1; j <= len(y); j++ {
			cost := 0
			if x[i-1] != y[j-1] {
				cost = 1
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && x[i-1] == y[j-2] && x[i-2] == y[j-1] {
				cur[j] = min(cur[j], prev2[j-2]+1)
			}
		}
		prev2, prev = prev, cur
	}
	return prev[len(y)]
}
func lexeme(s string) string {
	return "'" + strings.ReplaceAll(strings.ReplaceAll(s, "\\", "\\\\"), "'", "''") + "'"
}
func (s *Service) searchAlternatives(ctx context.Context, tx pgx.Tx, inbox string, words []searchWord) ([]searchAlternative, error) {
	out := []searchAlternative{}
	if _, e := tx.Exec(ctx, `SELECT set_config('pg_trgm.similarity_threshold','0.12',true)`); e != nil {
		return nil, e
	}
	for i, w := range words {
		if w.literal {
			out = append(out, searchAlternative{Group: i, Literal: w.text})
			continue
		}
		var normalized string
		if e := tx.QueryRow(ctx, `SELECT mail_search_normalize($1)`, w.text).Scan(&normalized); e != nil {
			return nil, e
		}
		var exact string
		if e := tx.QueryRow(ctx, `SELECT phraseto_tsquery('simple',$1)::text`, normalized).Scan(&exact); e != nil {
			return nil, e
		}
		if exact == "" {
			return nil, errInvalid
		}
		out = append(out, searchAlternative{Group: i, Expression: exact})
		n := utf8.RuneCountInString(normalized)
		natural := !w.phrase
		for _, r := range normalized {
			if !unicode.IsLetter(r) && !unicode.IsMark(r) {
				natural = false
			}
		}
		if !natural {
			continue
		}
		if i == len(words)-1 && n >= 3 {
			out = append(out, searchAlternative{Group: i, Expression: "(" + lexeme(normalized) + ":*) & !(" + exact + ")", Cost: 1})
		}
		edits := 0
		if n >= 4 {
			edits = 1
		}
		if n >= 9 {
			edits = 2
		}
		if edits == 0 {
			continue
		}
		rows, e := tx.Query(ctx, `SELECT term FROM mail_search_terms WHERE inbox_id=$1::uuid AND term OPERATOR(public.%) $2
 AND char_length(term) BETWEEN $3 AND $4 AND term<>$2
 ORDER BY public.similarity(term,$2) DESC,documents DESC,term LIMIT 32`, inbox, normalized, n-edits, n+edits)
		if e != nil {
			return nil, e
		}
		type candidate struct {
			word     string
			distance int
		}
		candidates := []candidate{}
		for rows.Next() {
			var term string
			if e = rows.Scan(&term); e != nil {
				rows.Close()
				return nil, e
			}
			d := searchDistance(normalized, term, edits)
			if d <= edits {
				candidates = append(candidates, candidate{term, d})
			}
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return nil, e
		}
		sort.SliceStable(candidates, func(a, b int) bool { return candidates[a].distance < candidates[b].distance })
		for _, c := range candidates[:min(3, len(candidates))] {
			out = append(out, searchAlternative{Group: i, Expression: "(" + lexeme(c.word) + ") & !(" + exact + ")", Cost: 10 + c.distance})
		}
	}
	return out, nil
}

// Search is the application contract; PostgreSQL is its only current adapter.
func (s *Service) Search(ctx context.Context, actor, inbox string, in SearchInput, token string, limit int) (SearchPage, error) {
	out := SearchPage{Items: []SearchHit{}, Backend: "postgresql"}
	words, e := parseSearch(&in)
	if e != nil || limit < 1 || limit > 50 {
		return out, errInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	tx, _, e := s.begin(ctx, actor, inbox, false)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SET LOCAL statement_timeout='2500ms'; SET LOCAL jit=off; SET LOCAL plan_cache_mode=force_custom_plan; SET LOCAL max_parallel_workers_per_gather=0`); e != nil {
		return out, e
	}
	data, _ := json.Marshal(in)
	hash := sha256.Sum256(append([]byte(searchGeneration), data...))
	digest := hex.EncodeToString(hash[:])
	var revision, listRevision, reading int64
	e = tx.QueryRow(ctx, `SELECT search_revision,list_revision,
 read_revision
 FROM mail_inbox_state WHERE inbox_id=$1::uuid`, inbox).Scan(&revision, &listRevision, &reading)
	if e != nil {
		return out, e
	}
	if !in.Unread {
		reading = 0
	}
	c := cursor{Kind: "search", Actor: actor, Inbox: inbox, Folder: digest, Limit: limit, Revision: revision, Watermark: listRevision, ReadRevision: reading}
	if token != "" {
		c, e = s.parse(token, c)
		if e != nil {
			return out, e
		}
		if c.Revision != revision || c.Watermark != listRevision || c.ReadRevision != reading {
			return out, errStale
		}
	}
	if out.HistoryState, e = history(ctx, tx, inbox); e != nil {
		return out, e
	}
	e = tx.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE failed) FROM mail_search_pending WHERE inbox_id=$1::uuid`, inbox).Scan(&out.Pending, &out.Failed)
	if e != nil {
		return out, e
	}
	e = tx.QueryRow(ctx, `SELECT count(*) FROM mail_search_documents d JOIN mail_messages m ON m.id=d.message_id AND m.search_revision=d.revision WHERE d.inbox_id=$1::uuid AND d.coverage='partial'`, inbox).Scan(&out.Partial)
	if e != nil {
		return out, e
	}
	alternatives, e := s.searchAlternatives(ctx, tx, inbox, words)
	if e != nil {
		return out, e
	}
	encoded, e := json.Marshal(alternatives)
	if e != nil {
		return out, e
	}
	// The relational filter runs before conversation grouping and page limits.
	filters := ` FROM mail_messages m JOIN mail_search_documents d ON d.message_id=m.id AND d.revision=m.search_revision
 JOIN mail_threads t ON t.id=m.thread_id `
	if len(words) > 0 {
		filters += ` JOIN covered c ON c.message_id=m.id `
	}
	filters += ` WHERE m.inbox_id=$2::uuid
 AND (($4='' AND t.folder IN ('inbox','archive')) OR t.folder=$4 OR ($4='favorites' AND m.is_favorite) OR ($4='sent' AND m.direction='outbound' AND t.folder NOT IN ('spam','trash')))
 AND ($5='' OR d.senders @> ARRAY[$5]::text[]) AND ($6='' OR d.recipients @> ARRAY[$6]::text[])
 AND ($7::timestamptz IS NULL OR m.occurred_at>=$7) AND ($8::timestamptz IS NULL OR m.occurred_at<$8)
 AND (NOT $9 OR (m.direction='inbound' AND NOT EXISTS(SELECT 1 FROM mail_shared_reads r WHERE r.message_id=m.id)))
 AND (NOT $10 OR EXISTS(SELECT 1 FROM mail_attachments a WHERE a.message_id=m.id))`
	// Each alternative is parameterized independently so PostgreSQL can estimate
	// selective and corpus-wide lexemes instead of a generic JSON recordset join.
	branches := []string{}
	terms := []any{}
	for _, alternative := range alternatives {
		parameter := "$" + strconv.Itoa(18+len(terms))
		condition := "c.vector @@ " + parameter + "::tsquery"
		value := alternative.Expression
		if alternative.Literal != "" {
			condition = "c.literals @> ARRAY[" + parameter + "::text]"
			value = alternative.Literal
		}
		terms = append(terms, value)
		branches = append(branches, `SELECT c.message_id,`+strconv.Itoa(alternative.Group)+` AS group_id,`+strconv.Itoa(alternative.Cost)+` AS cost,4-c.field AS field_score,c.ordinal FROM mail_search_chunks c WHERE c.inbox_id=$2::uuid AND `+condition)
	}
	if len(branches) == 0 {
		branches = append(branches, `SELECT NULL::uuid AS message_id,0 AS group_id,0 AS cost,0 AS field_score,0 AS ordinal WHERE false`)
	}
	covered := `SELECT message_id,max(cost) AS tier,sum(cost)::bigint AS cost,sum(field_score)::bigint AS score,min(ordinal) AS ordinal FROM matched GROUP BY message_id HAVING count(*)=$11`
	if len(words) == 1 {
		covered = `SELECT message_id,cost AS tier,cost::bigint AS cost,field_score::bigint AS score,ordinal FROM matched`
	}
	prefix := `WITH parameters AS (SELECT $1::uuid,$3::jsonb,$11::int), raw_matches AS (` + strings.Join(branches, ` UNION ALL `) + `),
 matched AS (SELECT DISTINCT ON (message_id,group_id) message_id,group_id,cost,field_score,ordinal FROM raw_matches ORDER BY message_id,group_id,cost,field_score DESC,ordinal),
 covered AS (` + covered + `), filtered AS (SELECT m.id,m.thread_id,m.occurred_at,`
	rankFields := `0 AS tier,0::bigint AS cost,0::bigint AS score,0 AS ordinal`
	if len(words) > 0 {
		rankFields = `c.tier,c.cost,c.score,c.ordinal`
	}
	order := `tier,cost,score DESC,occurred_at DESC,id DESC`
	if in.Sort == "newest" {
		order = `occurred_at DESC,id DESC`
	}
	// Counting only needs complete message coverage, not the ranking sorts used
	// to choose a representative hit. Distinct conversation IDs remove chunk,
	// alternative and message duplicates after the same canonical filters.
	countCovered := `SELECT message_id FROM raw_matches`
	if len(words) > 1 {
		countCovered += ` GROUP BY message_id HAVING count(DISTINCT group_id)=$11`
	}
	countQuery := `WITH parameters AS (SELECT $1::uuid,$3::jsonb,$11::int), raw_matches AS (` + strings.Join(branches, ` UNION ALL `) + `),
 covered AS (` + countCovered + `) SELECT count(DISTINCT m.thread_id)` + filters
	// Count all matching conversations, independently of the continuation cursor.
	// Alternative parameters follow the eleven shared filter parameters here.
	countQuery = searchCountParameter.ReplaceAllStringFunc(countQuery, func(parameter string) string {
		n, _ := strconv.Atoi(parameter[1:])
		if n >= 18 {
			return "$" + strconv.Itoa(n-6)
		}
		return parameter
	})
	countArgs := []any{actor, inbox, encoded, in.Folder, in.From, in.To, in.After, in.Before, in.Unread, in.Attachments, len(words)}
	countArgs = append(countArgs, terms...)
	if e = tx.QueryRow(ctx, countQuery, countArgs...).Scan(&out.TotalThreads); e != nil {
		return out, e
	}
	if token == "" && len(words) == 1 && !words[0].phrase && !words[0].literal && in.Sort == "relevance" {
		fast, ok, err := s.searchExactFirstPage(ctx, tx, actor, inbox, in, words[0].text, limit, c)
		if err != nil {
			return out, err
		}
		if ok {
			out.Items = fast.Items
			out.NextCursor = fast.NextCursor
			return out, tx.Commit(ctx)
		}
	}
	query := prefix + rankFields + filters + `), ranked AS (SELECT *,row_number() OVER(PARTITION BY thread_id ORDER BY ` + order + `) AS position FROM filtered),
 page AS (SELECT * FROM ranked WHERE position=1 AND ($12::uuid IS NULL OR `
	if in.Sort == "newest" {
		query += `(occurred_at,id)<($13::timestamptz,$12::uuid)`
	} else {
		query += `(tier,cost,-score,-extract(epoch FROM occurred_at),id) > ($14::int,$15::bigint,-$16::bigint,-extract(epoch FROM $13::timestamptz),$12::uuid)`
		order = `tier,cost,score DESC,occurred_at DESC,id ASC`
	}
	// Relevance uses ascending ID for an unambiguous signed keyset tie-breaker.
	if in.Sort != "newest" {
		query = strings.ReplaceAll(query, "occurred_at DESC,id DESC", "occurred_at DESC,id ASC")
	}
	query += `) ORDER BY ` + order + ` LIMIT $17)
 SELECT p.id::text,p.thread_id::text,p.occurred_at,(SELECT metadata FROM mail_messages WHERE id=p.id),p.tier,p.cost,p.score,
 COALESCE((SELECT left(c.body,480) FROM mail_search_chunks c WHERE c.message_id=p.id AND c.ordinal=p.ordinal),''),(SELECT is_favorite FROM mail_messages WHERE id=p.id) FROM page p ORDER BY ` + order
	var afterID, afterAt any
	if c.AfterID != "" {
		afterID = c.AfterID
		afterAt = c.AfterAt
	}
	// Keep all argument types defined even in date-only ordering.
	if in.Sort == "newest" {
		query = strings.Replace(query, "WHERE position=1 AND", "WHERE $14::int>=0 AND $15::bigint>=0 AND $16::bigint>=0 AND position=1 AND", 1)
	}
	args := []any{actor, inbox, encoded, in.Folder, in.From, in.To, in.After, in.Before, in.Unread, in.Attachments, len(words), afterID, afterAt, c.Tier, c.Cost, c.Score, limit + 1}
	args = append(args, terms...)
	rows, e := tx.Query(ctx, query, args...)
	if e != nil {
		return out, e
	}
	type rankedHit struct {
		hit         SearchHit
		thread      string
		tier        int
		cost, score int64
	}
	hits := []rankedHit{}
	for rows.Next() {
		var h rankedHit
		var meta []byte
		if e = rows.Scan(&h.hit.MessageID, &h.thread, &h.hit.OccurredAt, &meta, &h.tier, &h.cost, &h.score, &h.hit.Excerpt, &h.hit.IsFavorite); e != nil {
			rows.Close()
			return out, e
		}
		var env Envelope
		if e = json.Unmarshal(meta, &env); e != nil {
			rows.Close()
			return out, e
		}
		h.hit.Subject = env.Subject
		h.hit.Sender = readableAddress(env.From)
		h.hit.Match = "exact"
		if h.tier > 1 {
			h.hit.Match = "corrected"
		} else if h.tier == 1 {
			h.hit.Match = "prefix"
		}
		hits = append(hits, h)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	more := len(hits) > limit
	if more {
		hits = hits[:limit]
	}
	for _, h := range hits {
		h.hit.Thread, e = getThread(ctx, tx, actor, inbox, h.thread)
		if e != nil {
			return out, e
		}
		out.Items = append(out.Items, h.hit)
	}
	if more {
		last := hits[len(hits)-1]
		c.AfterID = last.hit.MessageID
		c.AfterAt = last.hit.OccurredAt
		c.Tier = last.tier
		c.Cost = last.cost
		c.Score = last.score
		out.NextCursor, e = s.sign(c)
		if e != nil {
			return out, e
		}
	}
	return out, tx.Commit(ctx)
}
