// Standalone synthetic differential-test probe; testdata is not a Go package
// discovered by go list ./..., and is never an application entrypoint.
package main

import (
	"bufio"
	"encoding/json"
	"github.com/yetone/alma/server-go/internal/toritokenizer"
	"os"
)

func main() {
	s := bufio.NewScanner(os.Stdin)
	s.Buffer(make([]byte, 4096), 4*1024*1024)
	out := json.NewEncoder(os.Stdout)
	for s.Scan() {
		var r struct {
			Text      string
			Operation string
			Mode      string
		}
		if json.Unmarshal(s.Bytes(), &r) != nil {
			os.Exit(2)
		}
		var v string
		var err error
		switch r.Operation {
		case "tokenize":
			v, err = toritokenizer.Tokenize(r.Text)
		case "index":
			v, err = toritokenizer.PrepareIndex(r.Text)
		case "query":
			v, err = toritokenizer.LiteralMatch(r.Text, r.Mode)
		default:
			os.Exit(3)
		}
		o := map[string]string{"text": v}
		if err != nil {
			o = map[string]string{"error": err.Error()}
		}
		if out.Encode(o) != nil {
			os.Exit(4)
		}
	}
	if s.Err() != nil {
		os.Exit(5)
	}
}
