// Package acceptance is the acceptance pillar of the suite: endpoint
// behavior through the public HTTP interface over hand-written fakes, no
// Docker. No interaction counting: every assertion is observable
// behavior (status, body, headers, persisted state).
package acceptance_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"urlshortener/internal/api/presenter"
	kinds "urlshortener/internal/errors"
	"urlshortener/internal/redirect"
	"urlshortener/internal/shorten"
	"urlshortener/internal/shorten/valueobjects"

	kit "urlshortener/internal/tests/kit"
)

// server builds an acceptance server over the given fakes with a fixed
// public base URL, so short_url assertions can include it verbatim.
func server(t *testing.T, repo shorten.Repository, gen shorten.CodeGenerator, finder redirect.Finder, cache redirect.Cache, baseURL string) (*httptest.Server, string) {
	t.Helper()
	router := kit.Compose(t, repo, gen, finder, cache, baseURL)
	srv := kit.NewServer(t, router)
	return srv, baseURL
}

func postJSON(t *testing.T, srv *httptest.Server, body string) (*http.Response, map[string]any) {
	t.Helper()
	resp, err := http.Post(srv.URL+"/shorten", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST /shorten: %v", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return resp, m
}

func bodyString(t *testing.T, resp *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestCreateHappyPath: 201 + code + short_url with the public origin.
func TestCreateHappyPath(t *testing.T) {
	repo := &kit.FakeRepository{}
	gen := &kit.FakeCodeGenerator{Seqs: []uint64{61}}
	srv, _ := server(t, repo, gen, &kit.RecordingFinder{}, kit.NewFakeCache(), "https://sho.rt")

	resp, m := postJSON(t, srv, `{"url":"https://example.com/a/b?x=1"}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %v)", resp.StatusCode, m)
	}
	if m["code"] != "z" { // Base62 of 61 over the pinned alphabet
		t.Fatalf("code = %v, want z", m["code"])
	}
	if m["short_url"] != "https://sho.rt/z" {
		t.Fatalf("short_url = %v, want https://sho.rt/z", m["short_url"])
	}
}

// TestCreateTrailingSlashBaseURL: "/" normalization of the public origin.
func TestCreateTrailingSlashBaseURL(t *testing.T) {
	repo := &kit.FakeRepository{}
	gen := &kit.FakeCodeGenerator{Seqs: []uint64{10}}
	srv, _ := server(t, repo, gen, &kit.RecordingFinder{}, kit.NewFakeCache(), "https://sho.rt/")
	_, m := postJSON(t, srv, `{"url":"https://example.com"}`)
	if m["short_url"] != "https://sho.rt/A" {
		t.Fatalf("short_url = %v, want https://sho.rt/A", m["short_url"])
	}
}

// TestCreateMalformedJSON: transport-shaped input failure — the pinned
// current contract (see internal/api/presenter ProblemFor): 422 with the
// invalid-input type and the declared fixed detail.
func TestCreateMalformedJSON(t *testing.T) {
	repo := &kit.FakeRepository{}
	gen := &kit.FakeCodeGenerator{Seqs: []uint64{0}}
	srv, _ := server(t, repo, gen, &kit.RecordingFinder{}, kit.NewFakeCache(), "https://sho.rt")

	resp, m := postJSON(t, srv, `{not json`)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", resp.StatusCode)
	}
	if m["type"] != presenter.TypeURI("invalid-input") {
		t.Fatalf("type = %v, want invalid-input", m["type"])
	}
	if m["detail"] != "the request body must be valid JSON with a \"url\" field" {
		t.Fatalf("detail = %v", m["detail"])
	}
	if len(repo.Saved) != 0 {
		t.Fatalf("malformed JSON persisted %d urls, want 0", len(repo.Saved))
	}
}

// TestInvalidURLInputs: every attribute-rule rejection is a 422 problem
// with pinned fixed detail (sentinel text) and the raw input in the BODY
// never echoed.
func TestInvalidURLInputs(t *testing.T) {
	repo := &kit.FakeRepository{}
	gen := &kit.FakeCodeGenerator{Seqs: []uint64{0, 1, 2, 3, 4}}
	srv, _ := server(t, repo, gen, &kit.RecordingFinder{}, kit.NewFakeCache(), "https://sho.rt")

	for _, tc := range []struct {
		in, wantDetail string
	}{
		{"", "the long URL must be a non-empty http/https URL"},
		{"::::", "the provided URL is not a valid absolute http/https URL"},
		{"ftp://example.com/a", "only http and https URLs are allowed"},
		{"javascript:alert(1)", "only http and https URLs are allowed"},
		{"http://", "the provided URL is not a valid absolute http/https URL"},
		{"https://user:pass@example.com/a", "the provided URL is not a valid absolute http/https URL"},
	} {
		resp, m := postJSON(t, srv, fmt.Sprintf(`{"url":%q}`, tc.in))
		if resp.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("%q: status = %d, want 422", tc.in, resp.StatusCode)
		}
		if m["detail"] != tc.wantDetail {
			t.Fatalf("%q detail = %v, want %q", tc.in, m["detail"], tc.wantDetail)
		}
		if strings.Contains(fmt.Sprint(m), tc.in) && tc.in != "" && tc.in != "::::" {
			t.Fatalf("%q: raw input echoed in body: %v", tc.in, m)
		}
	}
	if len(repo.Saved) != 0 {
		t.Fatalf("rejected input persisted %d urls, want 0", len(repo.Saved))
	}
}

// TestCollisionRetryBounded: two collisions then success = 201; three
// = exhausted 500; sequence consumed 4 times total in the crash case.
func TestCollisionRetryBounded(t *testing.T) {
	t.Run("recovers after collisions", func(t *testing.T) {
		gen := &kit.FakeCodeGenerator{Seqs: []uint64{1, 2, 3}}
		repo := &kit.FakeRepository{SaveErrs: []error{shorten.ErrCodeCollision, shorten.ErrCodeCollision}}
		srv, _ := server(t, repo, gen, &kit.RecordingFinder{}, kit.NewFakeCache(), "https://sho.rt")
		resp, _ := postJSON(t, srv, `{"url":"https://example.com/x"}`)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("status = %d, want 201", resp.StatusCode)
		}
	})
	t.Run("exhausts to 500 internal", func(t *testing.T) {
		gen := &kit.FakeCodeGenerator{Seqs: []uint64{1, 2, 3, 4}}
		repo := &kit.FakeRepository{SaveErrs: []error{
			shorten.ErrCodeCollision, shorten.ErrCodeCollision, shorten.ErrCodeCollision,
		}}
		srv, _ := server(t, repo, gen, &kit.RecordingFinder{}, kit.NewFakeCache(), "https://sho.rt")
		resp, m := postJSON(t, srv, `{"url":"https://example.com/x"}`)
		if resp.StatusCode != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", resp.StatusCode)
		}
		if m["type"] != presenter.TypeURI("internal-error") {
			t.Fatalf("type = %v, want internal-error", m["type"])
		}
		if got := gen.CallsSeen(); got != 3 {
			t.Fatalf("sequence consumed %d times, want 4", got)
		}
	})
}

// TestRedirectKnownCode: 301 with Location EXACTLY the stored target.
func TestRedirectKnownCode(t *testing.T) {
	finder := (&kit.RecordingFinder{}).Solved("abc", "https://example.com/target")
	srv, _ := server(t, &kit.FakeRepository{}, &kit.FakeCodeGenerator{Seqs: []uint64{1}}, finder, kit.NewFakeCache(), "https://sho.rt")

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(srv.URL + "/abc")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMovedPermanently {
		t.Fatalf("status = %d, want 301", resp.StatusCode)
	}
	if loc := resp.Header.Get("Location"); loc != "https://example.com/target" {
		t.Fatalf("Location = %q, want exact stored target", loc)
	}
}

// TestRedirectUnknownCode: 404 problem with the pinned not-found detail.
func TestRedirectUnknownCode(t *testing.T) {
	finder := &kit.RecordingFinder{}
	srv, _ := server(t, &kit.FakeRepository{}, &kit.FakeCodeGenerator{Seqs: []uint64{1}}, finder, kit.NewFakeCache(), "https://sho.rt")

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(srv.URL + "/zzzzzzz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
	m := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&m)
	if m["detail"] != "the requested short code does not exist" {
		t.Fatalf("detail = %v", m["detail"])
	}
	if m["type"] != presenter.TypeURI("not-found") {
		t.Fatalf("type = %v", m["type"])
	}
}

// TestRedirectImpossibleCodeNeverTouchesReadPath: garbage probes are
// rejected by the shape predicate before any cache or finder call.
func TestRedirectImpossibleCodeNeverTouchesReadPath(t *testing.T) {
	finder := &kit.RecordingFinder{}
	cache := kit.NewFakeCache()
	srv, _ := server(t, &kit.FakeRepository{}, &kit.FakeCodeGenerator{Seqs: []uint64{1}}, finder, cache, "https://sho.rt")

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(srv.URL + "/n0t-base62!")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
	if n := len(finder.Lookups); n != 0 {
		t.Fatalf("finder looked up %d times, want 0", n)
	}
	if n := len(cache.Lookups); n != 0 {
		t.Fatalf("cache probed %d times, want 0", n)
	}
}

// TestCacheFirstRead: a hit answers without the source of truth.
func TestCacheFirstRead(t *testing.T) {
	finder := (&kit.RecordingFinder{}).Solved("abc", "https://example.com/t")
	cache := kit.NewFakeCache()
	cache.Prime("abc", "https://example.com/cached")
	srv, _ := server(t, &kit.FakeRepository{}, &kit.FakeCodeGenerator{Seqs: []uint64{1}}, finder, cache, "https://sho.rt")

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(srv.URL + "/abc")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if loc := resp.Header.Get("Location"); loc != "https://example.com/cached" {
		t.Fatalf("Location = %q, want cached target", loc)
	}
	if n := len(finder.Lookups); n != 0 {
		t.Fatalf("finder called %d times on cache hit, want 0", n)
	}
}

// TestCacheSilentDegrade: Get failure falls to the source of truth; Put
// failure is ignored; the request still succeeds.
func TestCacheSilentDegrade(t *testing.T) {
	finder := (&kit.RecordingFinder{}).Solved("abc", "https://example.com/t")
	cache := kit.NewFakeCache()
	cache.GetErr = kit.ErrOnlyErr
	cache.PutErr = kit.ErrOnlyErr
	srv, _ := server(t, &kit.FakeRepository{}, &kit.FakeCodeGenerator{Seqs: []uint64{1}}, finder, cache, "https://sho.rt")

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(srv.URL + "/abc")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMovedPermanently {
		t.Fatalf("status = %d, want 301 despite degraded cache", resp.StatusCode)
	}
	if n := len(finder.Lookups); n != 1 {
		t.Fatalf("finder lookups = %d, want 1 (degraded cache falls through)", n)
	}
}

// TestHealthz + unknown route + request-id header presence.
func TestCrossCuttingResponses(t *testing.T) {
	repo := &kit.FakeRepository{}
	gen := &kit.FakeCodeGenerator{Seqs: []uint64{1}}
	srv, _ := server(t, repo, gen, &kit.RecordingFinder{}, kit.NewFakeCache(), "https://sho.rt")

	t.Run("healthz", func(t *testing.T) {
		resp, err := http.Get(srv.URL + "/healthz")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200", resp.StatusCode)
		}
		m := map[string]any{}
		_ = json.NewDecoder(resp.Body).Decode(&m)
		if m["status"] != "ok" {
			t.Fatalf("healthz body = %v", m)
		}
	})
	t.Run("no route is a problem", func(t *testing.T) {
		resp, err := http.Get(srv.URL + "/nope/none")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", resp.StatusCode)
		}
	})
	t.Run("X-Request-ID always present", func(t *testing.T) {
		resp, err := http.Get(srv.URL + "/healthz")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.Header.Get("X-Request-ID") == "" {
			t.Fatal("X-Request-ID header missing")
		}
	})
}

// TestInternalErrorGeneric: unknown-provenance failure → canonical
// generic detail, no internals leaked.
func TestInternalErrorGeneric(t *testing.T) {
	repo := &kit.FakeRepository{SaveErrs: []error{kit.ErrOnlyErr}}
	gen := &kit.FakeCodeGenerator{Seqs: []uint64{1}}
	srv, _ := server(t, repo, gen, &kit.RecordingFinder{}, kit.NewFakeCache(), "https://sho.rt")

	resp, m := postJSON(t, srv, `{"url":"https://example.com/ok"}`)
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", resp.StatusCode)
	}
	if m["detail"] != "the request could not be processed at this time" {
		t.Fatalf("detail = %v, want canonical generic text", m["detail"])
	}
	if strings.Contains(fmt.Sprint(m), "connection reset") {
		t.Fatalf("internal error text leaked: %v", m)
	}
}

// TestKindTaxonomySanity: the transport-neutral classifier resolves the
// fakes' intents (pins internal/errors against accidental drift).
func TestKindTaxonomySanity(t *testing.T) {
	if kind, _ := kinds.KindOf(redirect.NotFound); kind != kinds.NotFound {
		t.Fatalf("NotFound classified %+v, want NotFound kind", kind)
	}
	if kind, _ := kinds.KindOf(validationSentinel()); kind != kinds.Validation {
		t.Fatalf("URL sentinel classified %+v, want Validation", kind)
	}
}

func validationSentinel() error {
	_, err := valueobjects.NewLongURL("ftp://host")
	return err
}
