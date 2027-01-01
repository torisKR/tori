package toriftsop

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/yetone/alma/server-go/internal/toritokenizer"
)

func abstractReviewSnapshot() Snapshot {
	return Snapshot{"verified-tori", Version, toritokenizer.Profile, "complete", "contentful-no-map", "db-bound-exclusive", "verified"}
}

type wirePlan struct {
	Operation               Operation   `json:"operation"`
	Status                  string      `json:"status"`
	ExecutionAuthorized     bool        `json:"execution_authorized"`
	RequiresSameTransaction bool        `json:"requires_same_transaction"`
	Checks                  []Check     `json:"checks"`
	Writes                  []Statement `json:"writes"`
	Query                   *Statement  `json:"query"`
}

func wire(p Plan) wirePlan {
	w := wirePlan{p.Operation(), p.Status(), p.ExecutionAuthorized(), p.RequiresSameTransaction(), p.Checks(), p.Writes(), nil}
	if q, ok := p.Query(); ok {
		w.Query = &q
	}
	return w
}
func TestPairedReviewContractVectors(t *testing.T) {
	b, err := os.ReadFile("../../../tests/tori-fts-op/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Profile, Version string
		Cases            []struct {
			Name     string
			Snapshot Snapshot
			Request  Request
			Expected json.RawMessage
			Error    string
		}
	}
	if err = json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	if f.Profile != toritokenizer.Profile || f.Version != Version {
		t.Fatal("profile/version drift")
	}
	for _, v := range f.Cases {
		t.Run(v.Name, func(t *testing.T) {
			p, err := CompileReview(v.Snapshot, v.Request)
			if v.Error != "" {
				if err == nil || err.Error() != v.Error || p.Status() != "unavailable" || p.ExecutionAuthorized() || len(p.Writes()) != 0 || len(p.Checks()) != 0 {
					t.Fatalf("invalid request emitted plan: %s %v", p.Status(), err)
				}
				if _, ok := p.Query(); ok {
					t.Fatal("invalid request emitted MATCH")
				}
				return
			}
			if err != nil || p.ExecutionAuthorized() || p.Status() != "blocked-review-plan" {
				t.Fatalf("unexpected plan: %v", err)
			}
			actual, err := json.Marshal(wire(p))
			if err != nil {
				t.Fatal(err)
			}
			var want bytes.Buffer
			if err = json.Compact(&want, v.Expected); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(actual, want.Bytes()) {
				t.Fatalf("wire differs\ngot %s\nwant %s", actual, want.Bytes())
			}
		})
	}
}
func TestPlanCopiesNeverAuthorize(t *testing.T) {
	p, err := CompileReview(abstractReviewSnapshot(), Request{Operation: Replace, MessageID: "m", ThreadID: "t", Text: "東京"})
	if err != nil {
		t.Fatal(err)
	}
	p.Writes()[0].Args[0] = "other"
	p.Checks()[0].Statement.Args[0] = "other"
	if p.Writes()[0].Args[0] != "m" || p.Checks()[0].Statement.Args[0] != "m" || p.ExecutionAuthorized() {
		t.Fatal("mutable or executable specimen")
	}
	r := Request{Operation: SearchThread, ThreadID: "t", Query: "東京", Mode: "all", Limit: 3}
	p, err = CompileReview(abstractReviewSnapshot(), r)
	if err != nil {
		t.Fatal(err)
	}
	q, _ := p.Query()
	q.Args[0] = "arbitrary SQL"
	original, _ := p.Query()
	if original.Args[0] == "arbitrary SQL" || p.ExecutionAuthorized() {
		t.Fatal("mutable query or authority")
	}
	for _, id := range []string{strings.Repeat("中", MaxIDBytes/3+1), string([]byte{0xff})} {
		if _, err := CompileReview(abstractReviewSnapshot(), Request{Operation: DeleteMessage, MessageID: id, ThreadID: "t"}); err == nil {
			t.Fatal("invalid ID accepted")
		}
	}
}
