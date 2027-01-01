package toriupdate

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// The numeric bundle version deliberately matches the stable base;
// only the distinct signed prepackage preview identity establishes channel.
func previewPayload(base, seq, source, releaseID string) map[string]any {
	p := fixturePayload(base)
	build := base + "-preview.g" + source
	p["channel"] = "preview"
	p["build_version"] = build
	p["tag"] = "v" + build
	p["release_sequence"] = seq
	p["source_commit"] = source
	p["release_id"] = releaseID
	rid, _ := strconv.ParseInt(releaseID, 10, 64)
	for i, a := range p["assets"].([]map[string]any) {
		a["asset_id"] = strconv.FormatInt(rid*10+int64(i+1), 10)
		t := a["target"].(string)
		ext, _, _ := platform(t)
		name := "Tori-" + build + "-" + t + ext
		a["filename"] = name
		a["release_url"] = download + "v" + build + "/" + name
	}
	return p
}
func previewLocal() LocalBuild {
	l := localStable()
	p := previewPayload(l.Version, "40", strings.Repeat("e", 40), "100")
	l.PreviewOptIn = true
	l.SignedInstalledIdentity = signInstalledFixture(p, l.Target, syntheticPrivate)
	return l
}
func TestPreviewOptInNeedsActualDiscovery(t *testing.T) {
	l := previewLocal()
	// Existing checker does not implement preview discovery: RED.
	if _, ok := installedIdentity(l, syntheticPublic); !ok {
		t.Fatal("explicit preview opt-in with valid signed preview identity is unsupported")
	}
	r := CheckOfficial(context.Background(), l)
	if r.Status != TrustUnavailable || r.InstallReady() {
		t.Fatalf("production preview did not fail closed on absent reviewed trust: %+v", r)
	}
}

type previewFixture struct {
	payload, row map[string]any
	manifest     []byte
}

func makePreview(p map[string]any) previewFixture {
	e := signRaw(enc(p))
	tag := str(p, "tag")
	rid, _ := strconv.ParseInt(str(p, "release_id"), 10, 64)
	var assets []map[string]any
	for _, a := range p["assets"].([]map[string]any) {
		id, _ := strconv.ParseInt(str(a, "asset_id"), 10, 64)
		assets = append(assets, map[string]any{"id": id, "name": a["filename"], "state": "uploaded", "size": a["size_bytes"], "digest": "sha256:" + str(a, "sha256"), "browser_download_url": a["release_url"], "url": api + "/releases/assets/" + str(a, "asset_id")})
	}
	mid := rid*10 + 9
	assets = append(assets, map[string]any{"id": mid, "name": manifestName, "state": "uploaded", "size": len(e), "digest": "sha256:" + digest(e), "browser_download_url": download + tag + "/" + manifestName, "url": api + "/releases/assets/" + strconv.FormatInt(mid, 10)})
	return previewFixture{p, map[string]any{"id": rid, "tag_name": tag, "draft": false, "prerelease": true, "url": api + "/releases/" + str(p, "release_id"), "assets": assets, "body": "synthetic metadata only"}, e}
}
func replaceFixtureManifest(f *previewFixture, envelope []byte) {
	f.manifest = envelope
	for _, a := range f.row["assets"].([]map[string]any) {
		if a["name"] == manifestName {
			a["size"] = len(envelope)
			a["digest"] = "sha256:" + digest(envelope)
			return
		}
	}
	panic("synthetic manifest asset missing")
}
func sourceOnly() map[string]any {
	return map[string]any{"id": 99, "tag_name": historicalSourceTag, "draft": false, "prerelease": true, "url": api + "/releases/99", "assets": []any{}}
}
func stableRow() map[string]any {
	return map[string]any{"id": 98, "tag_name": "v9.0.0", "draft": false, "prerelease": false, "url": api + "/releases/98", "assets": []any{}}
}

type previewOpts struct {
	fixtures                                       []previewFixture
	pages, second                                  [][]map[string]any
	direct                                         map[string]any
	historyWrong, treeWrong, tagWrong, apiRedirect bool
	link                                           string
	secondLink                                     string
	linkPage                                       int
}

func previewTransport(t *testing.T, o previewOpts) *localTransport {
	t.Helper()
	if o.pages == nil {
		var rows []map[string]any
		for _, f := range o.fixtures {
			rows = append(rows, f.row)
		}
		o.pages = [][]map[string]any{rows}
	}
	var mu sync.Mutex
	pass := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "api.github.com" {
			switch {
			case r.URL.Path == "/repos/torisKR/tori":
				w.Write(enc(map[string]any{"id": 1518362903, "full_name": repository, "url": api}))
				return
			case r.URL.Path == "/repos/torisKR/tori/releases" && r.URL.Query().Get("per_page") == strconv.Itoa(previewPageSize):
				if o.apiRedirect {
					http.Redirect(w, r, "https://foreign.invalid/", http.StatusFound)
					return
				}
				page, _ := strconv.Atoi(r.URL.Query().Get("page"))
				mu.Lock()
				if page == 1 {
					pass++
				}
				n := pass
				mu.Unlock()
				pages := o.pages
				if n > 1 && o.second != nil {
					pages = o.second
				}
				if page == o.linkPage {
					link := o.link
					if n > 1 && o.secondLink != "" {
						link = o.secondLink
					}
					if link != "" {
						w.Header().Set("Link", link)
					}
				}
				if page >= 1 && page <= len(pages) {
					w.Write(enc(pages[page-1]))
					return
				}
				w.Write([]byte("[]"))
				return
			case strings.HasPrefix(r.URL.Path, "/repos/torisKR/tori/releases/"):
				if o.direct != nil {
					w.Write(enc(o.direct))
					return
				}
				id := strings.TrimPrefix(r.URL.Path, "/repos/torisKR/tori/releases/")
				for _, f := range o.fixtures {
					if str(f.payload, "release_id") == id {
						w.Write(enc(f.row))
						return
					}
				}
			case strings.HasPrefix(r.URL.Path, "/repos/torisKR/tori/git/ref/tags/"):
				tag := strings.TrimPrefix(r.URL.Path, "/repos/torisKR/tori/git/ref/tags/")
				sha := ""
				if tag == historicalSourceTag {
					sha = historicalSourceCommit
					if o.historyWrong {
						sha = strings.Repeat("a", 40)
					}
				} else {
					for _, f := range o.fixtures {
						if str(f.payload, "tag") == tag {
							sha = str(f.payload, "source_commit")
							if o.tagWrong {
								sha = strings.Repeat("8", 40)
							}
							break
						}
					}
				}
				if sha != "" {
					w.Write(enc(map[string]any{"ref": "refs/tags/" + tag, "url": api + "/git/refs/tags/" + tag, "object": map[string]any{"type": "commit", "sha": sha, "url": api + "/git/commits/" + sha}}))
					return
				}
			case strings.HasPrefix(r.URL.Path, "/repos/torisKR/tori/git/commits/"):
				sha := strings.TrimPrefix(r.URL.Path, "/repos/torisKR/tori/git/commits/")
				for _, f := range o.fixtures {
					if str(f.payload, "source_commit") == sha {
						tree := str(f.payload, "source_tree")
						if o.treeWrong {
							tree = strings.Repeat("9", 40)
						}
						w.Write(enc(map[string]any{"sha": sha, "url": api + "/git/commits/" + sha, "tree": map[string]any{"sha": tree, "url": api + "/git/trees/" + tree}}))
						return
					}
				}
			}
		}
		if r.Host == "github.com" && strings.HasSuffix(r.URL.Path, "/"+manifestName) {
			for _, f := range o.fixtures {
				if r.URL.Path == "/torisKR/tori/releases/download/"+str(f.payload, "tag")+"/"+manifestName {
					w.Write(f.manifest)
					return
				}
			}
		}
		http.NotFound(w, r)
	}))
	u, _ := url.Parse(srv.URL)
	tr := &http.Transport{Proxy: nil, DisableKeepAlives: true}
	t.Cleanup(func() { tr.CloseIdleConnections(); srv.Close() })
	return &localTransport{u: u, tr: tr}
}
func fixtureN(base, seq, src, id string) previewFixture {
	return makePreview(previewPayload(base, seq, strings.Repeat(src, 40), id))
}
func testNoCandidate(t *testing.T, l LocalBuild, o previewOpts) {
	t.Helper()
	tr := previewTransport(t, o)
	r := check(context.Background(), l, syntheticPublic, tr)
	if r.Status == SignedCandidate || r.Status == Current || r.HasVerifiedObservation() || r.InstallReady() {
		t.Fatalf("unexpected preview candidate %+v", r)
	}
}
func TestPreviewDiscoveryMaxSignedSequenceAndStableSeparation(t *testing.T) {
	low := fixtureN("0.1.0", "42", "b", "101")
	high := fixtureN("0.1.0", "45", "c", "102")
	// GitHub list order is intentionally not sequence order. Even a short page
	// is followed by the next exact fixed API page, and historical source-only
	// preview is verified but never considered native.
	o := previewOpts{fixtures: []previewFixture{low, high}, pages: [][]map[string]any{{low.row, sourceOnly()}, {stableRow(), high.row}}, linkPage: 1, link: "<" + api + "/releases?per_page=20&page=2>; rel=\"next\""}
	tr := previewTransport(t, o)
	l := previewLocal()
	r := check(context.Background(), l, syntheticPublic, tr)
	if r.Status != SignedCandidate || r.Version != str(high.payload, "build_version") || !r.HasVerifiedObservation() || r.InstallReady() {
		t.Fatalf("same-base maximum signed preview not selected %+v", r)
	}
	if e := r.VerifyArtifact(bytes.NewReader([]byte("fixture DMG only"))); e != nil {
		t.Fatal(e)
	}
	tr.mu.Lock()
	reqs := append([]string(nil), tr.requests...)
	tr.mu.Unlock()
	for _, u := range reqs {
		if strings.Contains(u, "/releases/latest") || strings.HasSuffix(u, ".dmg") || strings.HasSuffix(u, ".exe") {
			t.Fatalf("preview used stable latest or native download: %s", u)
		}
	}
	if !strings.Contains(strings.Join(reqs, "\n"), api+"/releases/102") {
		t.Fatal("selected official release ID not rechecked")
	}
	l.PreviousObservation = r
	// Exact repeat permitted, lower max relative to observed candidate denied.
	again := check(context.Background(), l, syntheticPublic, previewTransport(t, o))
	if again.Status != SignedCandidate || again.Version != r.Version {
		t.Fatal("exact preview observation repeat refused")
	}
	testNoCandidate(t, l, previewOpts{fixtures: []previewFixture{low}})
	next := fixtureN("0.1.1", "46", "d", "103")
	newer := check(context.Background(), l, syntheticPublic, previewTransport(t, previewOpts{fixtures: []previewFixture{low, high, next}}))
	if newer.Status != SignedCandidate || newer.Version != str(next.payload, "build_version") {
		t.Fatal("strictly higher base/sequence preview refused")
	}
	// Opt-in never switches an installed stable identity; without explicit
	// opt-in an installed preview identity cannot query any endpoint.
	for _, local := range []LocalBuild{func() LocalBuild { x := localStable(); x.PreviewOptIn = true; return x }(), func() LocalBuild { x := previewLocal(); x.PreviewOptIn = false; return x }()} {
		tr := previewTransport(t, o)
		got := check(context.Background(), local, syntheticPublic, tr)
		if got.Status != InstalledIdentityUnavailable || tr.count() != 0 {
			t.Fatal("implicit/cross-channel preview reached HTTP")
		}
	}
}
func TestPreviewCurrentAndOrderingNegatives(t *testing.T) {
	cur := fixtureN("0.1.0", "40", "e", "100")
	r := check(context.Background(), previewLocal(), syntheticPublic, previewTransport(t, previewOpts{fixtures: []previewFixture{cur}}))
	if r.Status != Current || r.Version != str(cur.payload, "build_version") || !r.HasVerifiedObservation() || r.InstallReady() {
		t.Fatalf("exact preview Current refused %+v", r)
	}
	for _, x := range []struct{ name, base, seq, src, id string }{
		{"lower sequence", "0.1.0", "39", "b", "101"},
		{"equal sequence different source", "0.1.0", "40", "b", "101"},
		{"same source newer sequence", "0.1.0", "41", "e", "101"},
	} {
		t.Run(x.name, func(t *testing.T) {
			f := fixtureN(x.base, x.seq, x.src, x.id)
			testNoCandidate(t, previewLocal(), previewOpts{fixtures: []previewFixture{f}})
		})
	}
	t.Run("base downgrade", func(t *testing.T) {
		l := previewLocal()
		l.Version = "0.2.0"
		p := previewPayload(l.Version, "40", strings.Repeat("e", 40), "100")
		l.SignedInstalledIdentity = signInstalledFixture(p, l.Target, syntheticPrivate)
		testNoCandidate(t, l, previewOpts{fixtures: []previewFixture{fixtureN("0.1.0", "50", "b", "101")}})
	})
	t.Run("published sequence-version regression", func(t *testing.T) {
		testNoCandidate(t, previewLocal(), previewOpts{fixtures: []previewFixture{fixtureN("0.2.0", "44", "b", "101"), fixtureN("0.1.0", "45", "c", "102")}})
	})
}
func TestPreviewInvalidOrAmbiguousReleaseDoesNotFallBack(t *testing.T) {
	for _, kind := range []string{"unsigned", "unsigned older", "bad signature with matching digest", "cross-channel signed envelope", "invalid sequence", "bad digest", "wrong asset id", "wrong prerelease", "draft", "wrong tag source", "wrong commit", "wrong tree", "missing manifest", "unknown prerelease", "historical asset", "historical wrong source", "duplicate sequence", "duplicate source", "duplicate tag", "duplicate release ID", "duplicate asset ID", "snapshot changed", "selected refetch mismatch", "foreign link", "foreign redirect", "empty page next", "truncated"} {
		t.Run(kind, func(t *testing.T) {
			low := fixtureN("0.1.0", "42", "b", "101")
			high := fixtureN("0.1.0", "45", "c", "102")
			o := previewOpts{fixtures: []previewFixture{low, high}}
			switch kind {
			case "unsigned":
				high.manifest = bytes.Repeat([]byte("x"), len(high.manifest))
				o.fixtures[1] = high
			case "unsigned older":
				low.manifest = bytes.Repeat([]byte("x"), len(low.manifest))
				o.fixtures[0] = low
			case "bad signature with matching digest":
				var envelope map[string]any
				_ = json.Unmarshal(high.manifest, &envelope)
				envelope["signature"] = strings.Repeat("A", 88)
				replaceFixtureManifest(&high, enc(envelope))
				o.fixtures[1] = high
			case "cross-channel signed envelope":
				stable := fixturePayload("0.1.0")
				stable["release_id"] = str(high.payload, "release_id")
				replaceFixtureManifest(&high, signRaw(enc(stable)))
				o.fixtures[1] = high
			case "invalid sequence":
				high.payload["release_sequence"] = "045"
				replaceFixtureManifest(&high, signRaw(enc(high.payload)))
				o.fixtures[1] = high

			case "bad digest":
				high.row["assets"].([]map[string]any)[0]["digest"] = "sha256:" + strings.Repeat("a", 64)
			case "wrong asset id":
				high.row["assets"].([]map[string]any)[0]["id"] = 888
			case "wrong prerelease":
				high.row["prerelease"] = false
			case "draft":
				high.row["draft"] = true
			case "wrong tag source":
				high.row["tag_name"] = "v0.1.0-preview.g" + strings.Repeat("d", 40)
			case "wrong commit":
				o.tagWrong = true
			case "wrong tree":
				o.treeWrong = true
			case "missing manifest":
				high.row["assets"] = high.row["assets"].([]map[string]any)[:2]
			case "unknown prerelease":
				s := sourceOnly()
				s["tag_name"] = "v0.1.0-alpha"
				o.pages = [][]map[string]any{{low.row, s, high.row}}
			case "historical asset":
				s := sourceOnly()
				s["assets"] = []any{map[string]any{"name": "undesired.exe"}}
				o.pages = [][]map[string]any{{low.row, s, high.row}}
			case "historical wrong source":
				o.pages = [][]map[string]any{{low.row, sourceOnly(), high.row}}
				o.historyWrong = true
			case "duplicate sequence":
				high = fixtureN("0.1.0", "42", "c", "102")
				o.fixtures[1] = high
			case "duplicate source":
				high = fixtureN("0.1.1", "45", "b", "102")
				o.fixtures[1] = high
			case "duplicate tag":
				o.pages = [][]map[string]any{{low.row, high.row}, {high.row}}
			case "duplicate release ID":
				high = fixtureN("0.1.0", "45", "c", "101")
				o.fixtures[1] = high
			case "duplicate asset ID":
				high.payload["assets"].([]map[string]any)[0]["asset_id"] = str(low.payload["assets"].([]map[string]any)[0], "asset_id")
				high = makePreview(high.payload)
				o.fixtures[1] = high
			case "snapshot changed":
				o.second = [][]map[string]any{{low.row}}
			case "selected refetch mismatch":
				o.direct = low.row
			case "foreign link":
				o.linkPage = 1
				o.link = "<https://foreign.invalid/releases?per_page=20&page=2>; rel=\"next\""
			case "foreign redirect":
				o.apiRedirect = true
			case "empty page next":
				o.linkPage = 2
				o.link = "<" + api + "/releases?per_page=20&page=3>; rel=\"next\""
			case "truncated":
				for i := 1; i <= maxPreviewPages; i++ {
					row := stableRow()
					row["id"] = 900 + i
					row["tag_name"] = "v9.0." + strconv.Itoa(i)
					row["url"] = api + "/releases/" + strconv.Itoa(900+i)
					o.pages = append(o.pages, []map[string]any{row})
				}
			}
			testNoCandidate(t, previewLocal(), o)
		})
	}
}
func TestPreviewDoesNotFallbackForMissingNewestTarget(t *testing.T) {
	local := previewLocal()
	local.Target = "macos-x86_64"
	installed := previewPayload(local.Version, "40", strings.Repeat("e", 40), "100")
	local.SignedInstalledIdentity = signInstalledFixture(installed, local.Target, syntheticPrivate)
	p := previewPayload("0.1.0", "42", strings.Repeat("b", 40), "101")
	// An older signed preview has the requested optional target, the maximum
	// signed sequence lacks it. No older artifact may be offered.
	var optional map[string]any
	b, _ := json.Marshal(p["assets"].([]map[string]any)[0])
	_ = json.Unmarshal(b, &optional)
	optional["target"] = "macos-x86_64"
	optional["asset_id"] = "1013"
	optional["filename"] = "Tori-" + str(p, "build_version") + "-macos-x86_64.dmg"
	optional["release_url"] = download + str(p, "tag") + "/" + str(optional, "filename")
	p["assets"] = append(p["assets"].([]map[string]any), optional)
	low := makePreview(p)
	high := fixtureN("0.1.0", "45", "c", "102")
	testNoCandidate(t, local, previewOpts{fixtures: []previewFixture{low, high}})
}

func TestPreviewPaginationLinkAndCandidateBound(t *testing.T) {
	base := api + "/releases?per_page=20&page="
	repoIDURL := "https://api.github.com/repositories/" + repositoryID + "/releases?per_page=20&page="
	for _, x := range []struct {
		link     string
		page     int
		next, ok bool
	}{
		{"", 1, false, true},
		{"<" + base + "2>; rel=\"next\", <" + repoIDURL + "4>; rel=\"last\"", 1, true, true},
		{"<" + base + "1>; rel=\"prev\", <" + repoIDURL + "1>; rel=\"first\"", 2, false, true},
		{"<" + base + "3>; rel=\"next\"", 1, false, false},
		{"<" + base + "2>; rel=\"next\", <" + base + "2>; rel=\"next\"", 1, false, false},
		{"<https://foreign.invalid/releases?per_page=20&page=2>; rel=\"next\"", 1, false, false},
		{"<https://api.github.com/repos/yetone/alma/releases?per_page=20&page=2>; rel=\"next\"", 1, false, false},
		{"<" + base + "2&extra=1>; rel=\"next\"", 1, false, false},
		{"<" + base + "02>; rel=\"next\"", 1, false, false},
		{"<" + base + "2>; rel=\"unknown\"", 1, false, false},
	} {
		next, ok := pageLinks([]string{x.link}, x.page)
		if x.link == "" {
			next, ok = pageLinks(nil, x.page)
		}
		if next != x.next || ok != x.ok {
			t.Fatalf("page link got %v/%v want %v/%v for %s", next, ok, x.next, x.ok, x.link)
		}
	}
	// More unreviewed preview entries than the bounded verification budget
	// are never silently truncated to an older candidate.
	var f []previewFixture
	for i := 0; i <= maxPreviewCandidates; i++ {
		source := strings.Repeat("a", 38) + strconv.FormatInt(int64(i+16), 16)
		p := previewPayload("0.1.0", strconv.Itoa(50+i), source, strconv.Itoa(200+i))
		f = append(f, makePreview(p))
	}
	tr := previewTransport(t, previewOpts{fixtures: f})
	r := check(context.Background(), previewLocal(), syntheticPublic, tr)
	if r.Status != VerificationFailed || r.HasVerifiedObservation() {
		t.Fatal("candidate cap silently truncated")
	}
	tr.mu.Lock()
	defer tr.mu.Unlock()
	for _, u := range tr.requests {
		if strings.HasSuffix(u, "/"+manifestName) {
			t.Fatal("manifest fetched before candidate budget verified")
		}
	}
}

func TestPreviewAdvertisedPagesCannotDisappear(t *testing.T) {
	low := fixtureN("0.1.0", "42", "b", "101")
	base := api + "/releases?per_page=20&page="
	for _, tc := range []struct{ name, link string }{
		{"advertised next page empty", "<" + base + "2>; rel=\"next\""},
		{"advertised last page hidden", "<" + base + "4>; rel=\"last\""},
		{"advertised last after terminal", "<" + base + "2>; rel=\"next\", <" + base + "4>; rel=\"last\""},
		{"advertised last leaves no terminal budget", "<" + base + "5>; rel=\"last\""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testNoCandidate(t, previewLocal(), previewOpts{fixtures: []previewFixture{low}, linkPage: 1, link: tc.link})
		})
	}
}

func TestPreviewConsistentKnownLastThenTerminalEmpty(t *testing.T) {
	low := fixtureN("0.1.0", "42", "b", "101")
	high := fixtureN("0.1.0", "45", "c", "102")
	base := api + "/releases?per_page=20&page="
	opts := previewOpts{fixtures: []previewFixture{low, high}, pages: [][]map[string]any{{low.row}, {high.row}}, linkPage: 1, link: "<" + base + "2>; rel=\"next\", <" + base + "2>; rel=\"last\""}
	result := check(context.Background(), previewLocal(), syntheticPublic, previewTransport(t, opts))
	if result.Status != SignedCandidate || result.Version != str(high.payload, "build_version") {
		t.Fatalf("consistent complete scan rejected %+v", result)
	}
}

func TestPreviewChangedPaginationHintsCannotPassRaceCheck(t *testing.T) {
	low := fixtureN("0.1.0", "42", "b", "101")
	// The release rows and terminal empty page are identical, but the official
	// Link assertion changed on the second scan. Never treat that as one snapshot.
	testNoCandidate(t, previewLocal(), previewOpts{fixtures: []previewFixture{low}, linkPage: 1, secondLink: "<" + api + "/releases?per_page=20&page=1>; rel=\"last\""})
}
