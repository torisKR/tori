// Package toriftsop compiles inert, scoped review plans for a prospective
// independent Tori generation. It opens no DB and exposes no executor or
// authority issuer. Never wire this to legacy routes before actual DB-bound
// ownership, same-transaction generation, external lease and app gates exist.
package toriftsop

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/yetone/alma/server-go/internal/toritokenizer"
)

const (
	Version        = "7"
	MaxIDBytes     = 1024
	MaxSearchLimit = 50
)

var (
	ErrUnavailable    = errors.New("Tori message FTS unavailable: verified independent generation required; no automatic reindex or fallback")
	ErrInvalidRequest = errors.New("invalid scoped FTS operation request")
	ErrUnsupported    = errors.New("FTS operation unsupported in review contract")
)

type Operation string

const (
	Replace       Operation = "replace-message" // create or reindex ONE same-profile derived row
	DeleteMessage Operation = "delete-message"
	DeleteThread  Operation = "delete-thread"
	SearchThread  Operation = "search-thread"
)

// Snapshot is descriptive, UNTRUSTED caller input: matching fields permit
// compilation of an inert specimen only. It proves neither a database
// identity nor a held lease and never authorizes SQL execution. No app
// caller can mint a production permit from these strings.
type Snapshot struct {
	Owner         string `json:"owner"`
	Version       string `json:"version"`
	Profile       string `json:"profile"`
	Generation    string `json:"generation"`
	Layout        string `json:"layout"`
	Lease         string `json:"lease"`
	CrossLanguage string `json:"cross_language"`
}

func reviewable(s Snapshot) bool {
	return s.Owner == "verified-tori" && s.Version == Version &&
		s.Profile == toritokenizer.Profile && s.Generation == "complete" &&
		s.Layout == "contentful-no-map" && s.Lease == "db-bound-exclusive" &&
		s.CrossLanguage == "verified"
}

// Request is a tagged value, not arbitrary SQL. Extraneous nonzero fields
// are rejected. Text is the caller's exact extracted raw message text;
// the future transaction-bound adapter must independently verify it comes
// from the matched raw row, not an arbitrary source.
type Request struct {
	Operation Operation `json:"operation"`
	MessageID string    `json:"message_id"`
	ThreadID  string    `json:"thread_id"`
	Text      string    `json:"text"`
	Query     string    `json:"query"`
	Mode      string    `json:"mode"`
	Limit     int       `json:"limit"`
}

// Statement contains fixed SQL plus separate bound parameters. No user text
// is interpolated into SQL. An expectation is a count to check in the SAME
// transaction before any write; it must never be ignored as a warning.
type Statement struct {
	SQL  string `json:"sql"`
	Args []any  `json:"args"`
}
type Check struct {
	Statement   Statement `json:"statement"`
	ExpectCount int       `json:"expect_count"`
}

// Plan has no exported mutable execution state or database handle. Caller
// evidence and SQL material do not convey a permit; ExecutionAuthorized is
// permanently false. Accessors return copies, not shared argument vectors.
type Plan struct {
	operation Operation
	checks    []Check
	writes    []Statement
	query     *Statement
}

func (p Plan) Operation() Operation { return p.operation }
func (p Plan) Status() string {
	if p.operation == "" {
		return "unavailable"
	}
	return "blocked-review-plan"
}
func (p Plan) ExecutionAuthorized() bool     { return false }
func (p Plan) RequiresSameTransaction() bool { return true }
func cloneStatement(s Statement) Statement {
	return Statement{SQL: s.SQL, Args: append([]any(nil), s.Args...)}
}
func (p Plan) Checks() []Check {
	out := make([]Check, len(p.checks))
	for i, c := range p.checks {
		out[i] = Check{Statement: cloneStatement(c.Statement), ExpectCount: c.ExpectCount}
	}
	return out
}
func (p Plan) Writes() []Statement {
	out := make([]Statement, len(p.writes))
	for i, w := range p.writes {
		out[i] = cloneStatement(w)
	}
	return out
}
func (p Plan) Query() (Statement, bool) {
	if p.query == nil {
		return Statement{}, false
	}
	return cloneStatement(*p.query), true
}
func stmt(sql string, args ...any) Statement { return Statement{SQL: sql, Args: args} }
func count(sql string, expect int, args ...any) Check {
	return Check{Statement: stmt(sql, args...), ExpectCount: expect}
}
func validID(s string) bool {
	return len(s) > 0 && len(s) <= MaxIDBytes && utf8.ValidString(s) && strings.IndexByte(s, 0) < 0
}

// Raw id has TEXT affinity and a primary-key index. Its only non-text
// byte alias is BLOB: probe both exact TEXT and BLOB keys, not a whole raw
// table CAST scan. FTS5 UNINDEXED fields have no affinity; CAST narrows the
// existing FTS scan to the requested logical ID, then rejects non-TEXT
// storage instead of treating it as a second ID or silently healing it.
// A complete generation still needs a separately verified global typed-ID
// and uniqueness invariant; no per-operation global integrity scan here.
const (
	wrongThreadFTS = "SELECT count(*) FROM messages_fts WHERE CAST(thread_id AS TEXT) = ? AND (typeof(message_id) != 'text' OR typeof(thread_id) != 'text')"
	sameRaw        = "SELECT count(*) FROM chat_messages WHERE id = ? AND thread_id = ? AND typeof(id) = 'text' AND typeof(thread_id) = 'text'"
	wrongRaw       = "SELECT count(*) FROM chat_messages WHERE (id = ? OR id = CAST(? AS BLOB)) AND (thread_id IS NOT ? OR typeof(id) != 'text' OR typeof(thread_id) != 'text')"
	wrongFTS       = "SELECT count(*) FROM messages_fts WHERE CAST(message_id AS TEXT) = ? AND (thread_id IS NOT ? OR typeof(message_id) != 'text' OR typeof(thread_id) != 'text')"
	deleteOne      = "DELETE FROM messages_fts WHERE message_id = ? AND thread_id = ?"
	insertOne      = "INSERT INTO messages_fts(message_id, thread_id, content) VALUES (?, ?, ?)"
	deleteByThread = "DELETE FROM messages_fts WHERE thread_id = ?"
	searchScoped   = "SELECT messages_fts.message_id FROM messages_fts JOIN chat_messages m ON m.id = messages_fts.message_id AND m.thread_id = messages_fts.thread_id WHERE messages_fts MATCH ? AND messages_fts.thread_id = ? AND typeof(messages_fts.message_id) = 'text' AND typeof(messages_fts.thread_id) = 'text' AND typeof(m.id) = 'text' AND typeof(m.thread_id) = 'text' ORDER BY messages_fts.rank, messages_fts.message_id LIMIT ?"
)

// CompileReview refuses unsupported/legacy/core-only generation snapshots
// before preparing any SQL. Matching assertions still return blocked plans
// only. Rebuild-all, legacy migration, map/contentless, global search and
// arbitrary/raw operations have no compiler branch.
func CompileReview(snapshot Snapshot, r Request) (Plan, error) {
	if !reviewable(snapshot) {
		return Plan{}, ErrUnavailable
	}
	switch r.Operation {
	case Replace:
		if !validID(r.MessageID) || !validID(r.ThreadID) || r.Query != "" || r.Mode != "" || r.Limit != 0 {
			return Plan{}, ErrInvalidRequest
		}
		tok, err := toritokenizer.PrepareIndex(r.Text)
		if err != nil {
			return Plan{}, err
		}
		p := Plan{operation: r.Operation,
			checks: []Check{count(sameRaw, 1, r.MessageID, r.ThreadID), count(wrongRaw, 0, r.MessageID, r.MessageID, r.ThreadID), count(wrongFTS, 0, r.MessageID, r.ThreadID)},
			writes: []Statement{stmt(deleteOne, r.MessageID, r.ThreadID)}}
		if r.Text != "" {
			p.writes = append(p.writes, stmt(insertOne, r.MessageID, r.ThreadID, tok))
		}
		return p, nil
	case DeleteMessage:
		if !validID(r.MessageID) || !validID(r.ThreadID) || r.Text != "" || r.Query != "" || r.Mode != "" || r.Limit != 0 {
			return Plan{}, ErrInvalidRequest
		}
		return Plan{operation: r.Operation,
			checks: []Check{count(wrongRaw, 0, r.MessageID, r.MessageID, r.ThreadID), count(wrongFTS, 0, r.MessageID, r.ThreadID)},
			writes: []Statement{stmt(deleteOne, r.MessageID, r.ThreadID)}}, nil
	case DeleteThread:
		if r.MessageID != "" || !validID(r.ThreadID) || r.Text != "" || r.Query != "" || r.Mode != "" || r.Limit != 0 {
			return Plan{}, ErrInvalidRequest
		}
		// Actual thread delete authorization + raw delete must share the future
		// adapter transaction. This specimen deletes only the matching derived rows.
		return Plan{operation: r.Operation, checks: []Check{count(wrongThreadFTS, 0, r.ThreadID)}, writes: []Statement{stmt(deleteByThread, r.ThreadID)}}, nil
	case SearchThread:
		if r.MessageID != "" || !validID(r.ThreadID) || r.Text != "" || r.Limit < 1 || r.Limit > MaxSearchLimit {
			return Plan{}, ErrInvalidRequest
		}
		q, err := toritokenizer.LiteralMatch(r.Query, r.Mode)
		if err != nil {
			return Plan{}, err
		}
		s := stmt(searchScoped, q, r.ThreadID, r.Limit)
		// Caller must retain actual visible/incognito/bot lane/workspace scope
		// authorization. This is NOT a replacement for the global search route.
		return Plan{operation: r.Operation, query: &s}, nil
	default:
		return Plan{}, ErrUnsupported
	}
}
