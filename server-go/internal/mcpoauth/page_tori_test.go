package mcpoauth

import (
	"strings"
	"testing"
)

func TestToriOAuthResultPage(t *testing.T) {
	for _, success := range []bool{false, true} {
		doc := string(page(success, `<sample>&"'`))
		for _, want := range []string{"<title>Tori - OAuth", "#FAF5EA", "#302B36", "#172432", "#E8F4F5", "#2A6246", "#9A3C46", "#A4E2BA", "#FF9E94", "setTimeout(() => window.close(), 2500)", "&lt;sample&gt;&amp;&#34;&#39;"} {
			if !strings.Contains(doc, want) {
				t.Errorf("success=%v missing %q", success, want)
			}
		}
		for _, old := range []string{"#282c34", "#e06c75", "#7299a0", "rgba(91, 166, 146", "<sample>"} {
			if strings.Contains(doc, old) {
				t.Errorf("success=%v retained %q", success, old)
			}
		}
	}
}
