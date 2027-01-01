package toriupdate

import (
	"context"
	"crypto/ed25519"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	previewPageSize        = 20
	maxPreviewPages        = 5 // a terminal empty page required within this fixed bound
	maxPreviewCandidates   = 16
	historicalSourceTag    = "v0.1.0-preview"
	historicalSourceCommit = "60caaf4e408475f30a18d87b241944eb53db9bb3"
)

type publishedCandidate struct {
	payload  map[string]any
	identity releaseIdentity
	selected *asset
}
type releaseSummary struct {
	ID, Tag, URL, Channel string
	Rows                  map[string]asset // native preview only; stable/source rows never selected
}

// Only exact immutable native preview tags are in the preview channel.
func previewTag(tag string) (source string, ok bool) {
	if !strings.HasPrefix(tag, "v") {
		return "", false
	}
	base, source, ok := strings.Cut(strings.TrimPrefix(tag, "v"), "-preview.g")
	if !ok || !validHex(source, 40) {
		return "", false
	}
	if _, ok = version(base); !ok {
		return "", false
	}
	return source, true
}
func releaseIdentityRow(rel map[string]any) (rid, tag string, ok bool) {
	rid = idNumber(rel["id"])
	tag = str(rel, "tag_name")
	return rid, tag, rid != "" && str(rel, "url") == api+"/releases/"+rid && exactFalse(rel["draft"])
}

// Verify signed manifest, exact official release row and every native asset
// ID/name/digest/size. The target may be absent in an older candidate; the
// selected newest candidate is never replaced with an older matching target.
func verifyPublishedMetadata(ctx context.Context, client *http.Client, rel map[string]any, channel, target string, key ed25519.PublicKey) (publishedCandidate, bool) {
	var none publishedCandidate
	rid, tag, ok := releaseIdentityRow(rel)
	if !ok {
		return none, false
	}
	pre, typed := rel["prerelease"].(bool)
	if !typed {
		return none, false
	}
	switch channel {
	case "stable":
		if pre || !strings.HasPrefix(tag, "v") {
			return none, false
		}
		if _, ok := version(strings.TrimPrefix(tag, "v")); !ok {
			return none, false
		}
	case "preview":
		if !pre {
			return none, false
		}
		if _, ok := previewTag(tag); !ok {
			return none, false
		}
	default:
		return none, false
	}
	rows, ok := releaseAssets(rel["assets"], tag)
	if !ok {
		return none, false
	}
	m, ok := rows[manifestName]
	if !ok || m.size > maxManifest {
		return none, false
	}
	raw, ok := getBytes(ctx, client, m.releaseURL, maxManifest, true)
	if !ok || int64(len(raw)) != m.size || digestBytes(raw) != m.digest {
		return none, false
	}
	p, hash, ok := verifyEnvelope(raw, key)
	if !ok || str(p, "channel") != channel || str(p, "tag") != tag || str(p, "release_id") != rid {
		return none, false
	}
	assets, ok := signedAssets(p["assets"], tag)
	if !ok || len(rows) != len(assets)+1 {
		return none, false
	}
	var selected *asset
	for _, a := range assets {
		r, ok := rows[a.name]
		if !ok || r.id != a.id || r.size != a.size || r.digest != a.digest || r.releaseURL != a.releaseURL {
			return none, false
		}
		if a.target == target {
			selected = &a
		}
	}
	return publishedCandidate{p, identityFrom(p, hash), selected}, true
}

func summarizeRow(rel map[string]any) (releaseSummary, bool) {
	var none releaseSummary
	rid, tag, ok := releaseIdentityRow(rel)
	if !ok {
		return none, false
	}
	pre, ok := rel["prerelease"].(bool)
	if !ok {
		return none, false
	}
	s := releaseSummary{ID: rid, Tag: tag, URL: str(rel, "url")}
	if !pre {
		if !strings.HasPrefix(tag, "v") {
			return none, false
		}
		if _, ok := version(strings.TrimPrefix(tag, "v")); !ok {
			return none, false
		}
		s.Channel = "stable"
		return s, true
	}
	if _, ok := previewTag(tag); !ok {
		// The historical public source-only preview predates the immutable
		// native channel. Only this exact tag with no uploaded assets is ignored;
		// it can never become a native candidate. Any other/nonempty prerelease
		// is ambiguous and stops discovery rather than hiding an unsigned update.
		a, typed := rel["assets"].([]any)
		if !typed || len(a) != 0 || tag != historicalSourceTag {
			return none, false
		}
		s.Channel = "historical-source-only"
		return s, true
	}
	s.Channel = "preview"
	rows, ok := releaseAssets(rel["assets"], tag)
	if !ok {
		return none, false
	}
	s.Rows = rows
	return s, true
}

// Fixed exact list URL; never follow Link header URLs, redirects, user
// strings, or another repository. A short page is not treated as proof of
// exhaustion: require an explicit subsequent empty page inside the cap.
// GitHub pagination links are never followed. An unexpected/malformed
// link or a purported next link on an empty page makes the scan unavailable.
var pageLink = regexp.MustCompile(`^<([^<>]+)>; rel="(first|prev|next|last)"$`)

type pagingHints struct{ Next, Last, First, Prev int64 }

func parsePageLinks(headers []string, current int) (pagingHints, bool) {
	var hints pagingHints
	seen := map[string]bool{}
	for _, line := range headers {
		for _, part := range strings.Split(line, ",") {
			m := pageLink.FindStringSubmatch(strings.TrimSpace(part))
			if len(m) != 3 || seen[m[2]] {
				return pagingHints{}, false
			}
			seen[m[2]] = true
			u, e := url.Parse(m[1])
			if e != nil || u.Scheme != "https" || u.Host != "api.github.com" || u.User != nil || u.Opaque != "" || u.Fragment != "" || u.RawPath != "" || u.ForceQuery {
				return pagingHints{}, false
			}
			if u.Path != "/repos/torisKR/tori/releases" && u.Path != "/repositories/"+repositoryID+"/releases" {
				return pagingHints{}, false
			}
			q, e := url.ParseQuery(u.RawQuery)
			if e != nil || len(q) != 2 || len(q["page"]) != 1 || len(q["per_page"]) != 1 || q.Get("per_page") != strconv.Itoa(previewPageSize) {
				return pagingHints{}, false
			}
			n, ok := integer(q.Get("page"), maxID, false)
			if !ok {
				return pagingHints{}, false
			}
			switch m[2] {
			case "next":
				if n != int64(current+1) {
					return pagingHints{}, false
				}
				hints.Next = n
			case "prev":
				if n != int64(current-1) {
					return pagingHints{}, false
				}
				hints.Prev = n
			case "first":
				if n != 1 {
					return pagingHints{}, false
				}
				hints.First = n
			case "last":
				hints.Last = n
			}
		}
	}
	if hints.Next > 0 && hints.Last > 0 && hints.Last < hints.Next {
		return pagingHints{}, false
	}
	return hints, true
}

// Boolean compatibility helper for the isolated Link shape tests.
func pageLinks(headers []string, current int) (bool, bool) {
	hints, ok := parsePageLinks(headers, current)
	return hints.Next != 0, ok
}
func previewPage(ctx context.Context, client *http.Client, page int) ([]map[string]any, pagingHints, bool) {
	if page < 1 || page > maxPreviewPages {
		return nil, pagingHints{}, false
	}
	u := api + "/releases?per_page=" + strconv.Itoa(previewPageSize) + "&page=" + strconv.Itoa(page)
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if e != nil {
		return nil, pagingHints{}, false
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Tori-Release-Check/1")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, e := client.Do(req)
	if e != nil {
		return nil, pagingHints{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > maxAPI || resp.Header.Get("Content-Encoding") != "" {
		return nil, pagingHints{}, false
	}
	hints, ok := parsePageLinks(resp.Header.Values("Link"), page)
	if !ok {
		return nil, pagingHints{}, false
	}
	raw, e := io.ReadAll(io.LimitReader(resp.Body, maxAPI+1))
	if e != nil || len(raw) > maxAPI {
		return nil, pagingHints{}, false
	}
	v, ok := decodeJSON(raw, maxAPI)
	if !ok {
		return nil, pagingHints{}, false
	}
	rows, ok := v.([]any)
	if !ok || len(rows) > previewPageSize || len(rows) == 0 && hints.Next != 0 {
		return nil, pagingHints{}, false
	}
	out := make([]map[string]any, 0, len(rows))
	for _, x := range rows {
		r, ok := x.(map[string]any)
		if !ok {
			return nil, pagingHints{}, false
		}
		out = append(out, r)
	}
	return out, hints, true
}

func verifyHistoricalSourceRef(ctx context.Context, client *http.Client) bool {
	ref, ok := getJSON(ctx, client, api+"/git/ref/tags/"+historicalSourceTag)
	if !ok || str(ref, "ref") != "refs/tags/"+historicalSourceTag || str(ref, "url") != api+"/git/refs/tags/"+historicalSourceTag {
		return false
	}
	obj, ok := ref["object"].(map[string]any)
	return ok && str(obj, "type") == "commit" && str(obj, "sha") == historicalSourceCommit && str(obj, "url") == api+"/git/commits/"+historicalSourceCommit
}

type previewScan struct {
	Summaries     [][]releaseSummary // retain pages/order and terminal empty page
	Pagination    []pagingHints      // retain official semantic Link assertions
	CandidateRows []map[string]any
}

func scanPreview(ctx context.Context, client *http.Client) (previewScan, bool) {
	var none previewScan
	var out previewScan
	tags, ids, sources, assetIDs := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	var last int64
	var expectNonempty bool
	for page := 1; page <= maxPreviewPages; page++ {
		rows, hints, ok := previewPage(ctx, client, page)
		if !ok {
			return none, false
		}
		// A terminal empty page is only evidence of completeness when it does
		// not contradict previously advertised nonempty pages. Never follow
		// a Link URL; retain its bounded semantic assertions across the scan.
		if hints.Last != 0 {
			if (last != 0 && last != hints.Last) || hints.Last >= maxPreviewPages {
				return none, false
			}
			last = hints.Last
		}
		if hints.Next >= maxPreviewPages || (last != 0 && hints.Next > last) {
			return none, false
		}
		if len(rows) == 0 {
			if expectNonempty || (last != 0 && int64(page) != last+1) {
				return none, false
			}
		} else if last != 0 && int64(page) > last {
			return none, false
		}
		expectNonempty = hints.Next != 0
		out.Pagination = append(out.Pagination, hints)
		summaries := make([]releaseSummary, 0, len(rows))
		for _, row := range rows {
			s, ok := summarizeRow(row)
			if !ok || tags[s.Tag] || ids[s.ID] {
				return none, false
			}
			tags[s.Tag] = true
			ids[s.ID] = true
			if s.Channel == "historical-source-only" && !verifyHistoricalSourceRef(ctx, client) {
				return none, false
			}
			summaries = append(summaries, s)
			if s.Channel == "preview" {
				for _, a := range s.Rows {
					if assetIDs[a.id] {
						return none, false
					}
					assetIDs[a.id] = true
				}
				src, _ := previewTag(s.Tag)
				if sources[src] || len(out.CandidateRows) >= maxPreviewCandidates {
					return none, false
				}
				sources[src] = true
				out.CandidateRows = append(out.CandidateRows, row)
			}
		}
		out.Summaries = append(out.Summaries, summaries)
		if len(rows) == 0 {
			return out, true
		}
	}
	// More pages may hide a greater signed sequence. Never claim newest.
	return none, false
}

// The official list is not ordered by authoritative source CI sequence.
// Verify every immutable preview row in the bounded complete scan, reject
// unsigned/malformed rows and sequence conflicts, then select the maximum.
// Re-read the entire projected list and the selected release by ID; a
// concurrent change or mismatch denies rather than falling back to older.
func discoverPreview(ctx context.Context, client *http.Client, target string, key ed25519.PublicKey) (publishedCandidate, bool) {
	var none publishedCandidate
	first, ok := scanPreview(ctx, client)
	if !ok || len(first.CandidateRows) == 0 {
		return none, false
	}
	type observed struct {
		candidate publishedCandidate
		summary   releaseSummary
	}
	var candidates []observed
	seenSeq := map[int64]bool{}
	for _, row := range first.CandidateRows {
		c, ok := verifyPublishedMetadata(ctx, client, row, "preview", target, key)
		if !ok || seenSeq[c.identity.Sequence] {
			return none, false
		}
		seenSeq[c.identity.Sequence] = true
		s, ok := summarizeRow(row)
		if !ok {
			return none, false
		}
		candidates = append(candidates, observed{c, s})
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].candidate.identity.Sequence < candidates[j].candidate.identity.Sequence
	})
	for i := 1; i < len(candidates); i++ {
		if compareVersion(candidates[i].candidate.identity.Version, candidates[i-1].candidate.identity.Version) < 0 {
			return none, false
		}
	}
	newest := candidates[len(candidates)-1]
	second, ok := scanPreview(ctx, client)
	if !ok || !reflect.DeepEqual(first.Summaries, second.Summaries) || !reflect.DeepEqual(first.Pagination, second.Pagination) {
		return none, false
	}
	release, ok := getJSON(ctx, client, api+"/releases/"+newest.summary.ID)
	if !ok {
		return none, false
	}
	current, ok := summarizeRow(release)
	if !ok || !reflect.DeepEqual(current, newest.summary) {
		return none, false
	}
	// The caller verifies the selected exact tag commit and source tree, then
	// enforces installed/previous-observation monotonic ordering. It never
	// downloads native bytes or selects another candidate on failure.
	return newest.candidate, true
}
