package acceptance_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"urlshortener/internal/shorten"
	kit "urlshortener/internal/tests/kit"
)

// newSecuredServer builds an acceptance server with the S7 guards enabled.
func newSecuredServer(t *testing.T, repo shorten.Repository, gen shorten.CodeGenerator, keys []string, rpm int) *httptest.Server {
	t.Helper()
	router := kit.ComposeSecured(t, repo, gen, &kit.RecordingFinder{}, kit.NewFakeCache(), "https://sho.rt", keys, rpm)
	return kit.NewServer(t, router)
}

// TestShortenRequiresAPIKey pins S7's auth rule: POST /shorten without a
// valid Bearer key is 401, and the read paths stay public.
func TestShortenRequiresAPIKey(t *testing.T) {
	repo := &kit.FakeRepository{}
	gen := &kit.FakeCodeGenerator{Codes: []string{"z"}}
	srv := newSecuredServer(t, repo, gen, []string{"secret-key-1"}, 60)

	// No header: 401.
	resp, m := postJSON(t, srv, `{"url":"https://example.com/a"}`)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no key: status = %d, want 401 (body %v)", resp.StatusCode, m)
	}
	if m["type"] != presenterType("unauthorized") {
		t.Fatalf("type = %v, want unauthorized", m["type"])
	}
	if len(repo.Saved) != 0 {
		t.Fatalf("unauthenticated request persisted %d urls", len(repo.Saved))
	}

	// Wrong key: 401.
	resp, _ = postJSONWithHeader(t, srv, `{"url":"https://example.com/a"}`, "Bearer wrong")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong key: status = %d, want 401", resp.StatusCode)
	}

	// Valid key: 201.
	resp, m = postJSONWithHeader(t, srv, `{"url":"https://example.com/a"}`, "Bearer secret-key-1")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("valid key: status = %d, want 201 (body %v)", resp.StatusCode, m)
	}
}

// TestRateLimitPerKey pins the per-owner quota: exceeding the configured RPM
// answers 429 with Retry-After; another key is unaffected.
func TestRateLimitPerKey(t *testing.T) {
	repo := &kit.FakeRepository{}
	gen := &kit.FakeCodeGenerator{Codes: []string{"z", "y", "x", "w"}}
	// The finder serves key-b's future code so the read path is checkable.
	finder := (&kit.RecordingFinder{}).Solved("x", "https://example.com/b1")
	router := kit.ComposeSecured(t, repo, gen, finder, kit.NewFakeCache(), "https://sho.rt", []string{"key-a", "key-b"}, 2)
	srv := kit.NewServer(t, router)

	// key-a: two requests pass, the third is 429.
	for i := range 2 {
		resp, _ := postJSONWithHeader(t, srv, `{"url":"https://example.com/r`+string(rune('0'+i))+`"}`, "Bearer key-a")
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("request %d: status = %d, want 201", i, resp.StatusCode)
		}
	}
	resp, m := postJSONWithHeader(t, srv, `{"url":"https://example.com/r2"}`, "Bearer key-a")
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("third request: status = %d, want 429 (body %v)", resp.StatusCode, m)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Fatal("429 lacks Retry-After")
	}
	if m["type"] != presenterType("rate-limited") {
		t.Fatalf("type = %v, want rate-limited", m["type"])
	}

	// key-b has its own bucket.
	resp, mB := postJSONWithHeader(t, srv, `{"url":"https://example.com/b1"}`, "Bearer key-b")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("key-b: status = %d, want 201", resp.StatusCode)
	}
	codeB, _ := mB["code"].(string)

	// Read path unaffected by quota.
	redir, err := noFollowGet(t, srv.URL+"/"+codeB)
	if err != nil {
		t.Fatal(err)
	}
	redir.Body.Close()
	if redir.StatusCode != http.StatusMovedPermanently {
		t.Fatalf("redirect behind quota: status = %d, want 301", redir.StatusCode)
	}
}
