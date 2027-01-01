package torichildlaunch

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

var errHealth = errors.New("Tori child health correlation failed")

// Challenge is a newly generated per-child launch correlation marker, not
// identity authentication or proof of a PID. Never log it or send it to a
// listener as a probe request. Future integration must use a new challenge per
// supervisor generation and prevent all late environment overrides.
type Challenge struct{ value string }

func NewChallenge() (Challenge, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return Challenge{}, errHealth
	}
	return Challenge{hex.EncodeToString(b[:])}, nil
}
func (c Challenge) Marker() string { return c.value }

// CorrelationEnv is the explicit final overlay only, not an environment
// allowlist and never merges os.Environ or authorizes starting a process.
func (c Challenge) CorrelationEnv(port int) ([]string, error) {
	if !digestPattern.MatchString(c.value) || port < 1 || port > 65535 {
		return nil, errHealth
	}
	return []string{"TORI_INSTANCE_ID=" + c.value, "TORI_SOURCE_PREVIEW=1", "ALMA_LISTEN_PORT=" + strconv.Itoa(port), "ALMA_STDIN_WATCHDOG=1"}, nil
}

// ProbeHealth implements the existing Node preview response contract:
// exact loopback /api/health, HTTP 200, single product+instance headers,
// JSON status=ok. It never follows redirects, uses an ambient proxy or
// supplies the marker in the request. It is only correlation; a verified
// process handle/liveness, strict private port and generation recheck before
// and after Prime remain necessary. No process is launched by this package.
func ProbeHealth(ctx context.Context, port int, c Challenge) error {
	if ctx == nil || ctx.Err() != nil || port < 1 || port > 65535 || !digestPattern.MatchString(c.value) {
		return errHealth
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	d := net.Dialer{Timeout: time.Second}
	tr := &http.Transport{Proxy: nil, DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 16 * 1024, ResponseHeaderTimeout: time.Second, DialContext: func(ctx context.Context, network, destination string) (net.Conn, error) {
		if destination != addr {
			return nil, errHealth
		}
		return d.DialContext(ctx, "tcp4", addr)
	}}
	defer tr.CloseIdleConnections()
	client := &http.Client{Timeout: 2 * time.Second, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/api/health", nil)
	if err != nil {
		return errHealth
	}
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := client.Do(req)
	if err != nil {
		return errHealth
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || hasTrailers(resp) || !matchingHeaders(resp.Header, c) {
		return errHealth
	}
	encoding := resp.Header.Values("Content-Encoding")
	if len(encoding) > 1 || len(encoding) == 1 && encoding[0] != "identity" {
		return errHealth
	}
	contentType := resp.Header.Values("Content-Type")
	if len(contentType) != 1 {
		return errHealth
	}
	if !strictJSONContentType(contentType[0]) {
		return errHealth
	}
	const limit = 32 * 1024
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	// HTTP trailers are available after EOF, even when a responder did
	// not declare them up front. This health protocol does not use them;
	// reject all, including a second contradictory correlation marker.
	if err != nil || len(body) > limit || hasTrailers(resp) || !matchingHeaders(resp.Header, c) || ctx.Err() != nil {
		return errHealth
	}
	m, err := jsonObject(body)
	if err != nil || !stringIs(m, "status", "ok") || ctx.Err() != nil {
		return errHealth
	}
	return nil
}

// The upstream health response uses ordinary initial headers only. The
// same check is used before and after the body to refuse ambiguous markers.
func matchingHeaders(h http.Header, c Challenge) bool {
	product, instance := h.Values("X-Tori-Source-Preview"), h.Values("X-Tori-Instance")
	return len(product) == 1 && product[0] == "1" && len(instance) == 1 && subtle.ConstantTimeCompare([]byte(instance[0]), []byte(c.value)) == 1
}
func hasTrailers(resp *http.Response) bool {
	return len(resp.Trailer) != 0 || len(resp.Header.Values("Trailer")) != 0
}

// Match the simple application/json protocol, allowing only an optional
// ordinary UTF-8 charset. ParseMediaType alone accepts encoded parameter
// names and deduplicates repeated identical parameters, which this strict
// protocol intentionally does not accept.
func strictJSONContentType(value string) bool {
	kind, params, err := mime.ParseMediaType(value)
	if err != nil || kind != "application/json" || len(params) > 1 || strings.Count(value, ";") != len(params) {
		return false
	}
	if len(params) == 0 {
		return true
	}
	if !strings.EqualFold(params["charset"], "utf-8") {
		return false
	}
	_, rawParam, _ := strings.Cut(value, ";")
	name, _, found := strings.Cut(rawParam, "=")
	return found && strings.EqualFold(strings.TrimSpace(name), "charset")
}
