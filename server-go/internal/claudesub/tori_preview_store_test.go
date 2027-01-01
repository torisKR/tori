package claudesub

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/yetone/alma/server-go/internal/jsonx"
)

func TestToriPreviewClaudeStorage(t *testing.T) {
	// Never consult the real OS credential store on macOS, even in the nonpreview control.
	t.Setenv("ALMA_TEST_AUTH_BASE", "https://synthetic.invalid")
	s := &Service{DataDir: t.TempDir(), Home: t.TempDir(), FindCLI: func() string { return "" }}
	const payload = `{"access_token":"synthetic-token","refresh_token":"synthetic-refresh","expires_at":2099999999999}`
	obj, err := jsonx.Parse([]byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TORI_SOURCE_PREVIEW", "0")
	if err := s.save(obj); err != nil || s.stored() == nil || s.cachedTokens() == nil {
		t.Fatal("nonpreview fixture")
	}
	path := filepath.Join(s.Home, ".claude", ".credentials.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"claudeAiOauth":{"accessToken":"synthetic-cli"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if s.cliCredentials() == nil {
		t.Fatal("nonpreview CLI fixture")
	}
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	if s.stored() != nil || s.cachedTokens() != nil || s.cliCredentials() != nil || s.IsAuthenticated() {
		t.Error("preview read credentials")
	}
	if v, err := s.AccessToken(context.Background()); v != nil || err == nil {
		t.Error("preview returned a token")
	}
	if err := s.save(obj); err == nil {
		t.Error("preview allowed store write")
	}
	s.Logout()
	raw, err := os.ReadFile(s.tokenPath())
	if err != nil || string(raw) != payload {
		t.Error("preview changed original token file")
	}
	s.maybeProbe()
	s.verMu.Lock()
	attempted := s.probing || !s.probedAt.IsZero()
	s.verMu.Unlock()
	if attempted {
		t.Error("preview scheduled CLI probe")
	}
}
