package acceptance_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	kit "urlshortener/internal/tests/kit"
)

// TestCreateWithExpiryRoundTrip pins S6: a creation with a future expires_at
// stores it and echoes it back.
func TestCreateWithExpiryRoundTrip(t *testing.T) {
	repo := &kit.FakeRepository{}
	gen := &kit.FakeCodeGenerator{Codes: []string{"z"}}
	srv, _ := server(t, repo, gen, &kit.RecordingFinder{}, kit.NewFakeCache(), "https://sho.rt")

	resp, m := postJSON(t, srv, `{"url":"https://example.com/a","expires_at":"2030-01-01T00:00:00Z"}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %v)", resp.StatusCode, m)
	}
	if m["expires_at"] != "2030-01-01T00:00:00Z" {
		t.Fatalf("expires_at = %v, want the requested timestamp", m["expires_at"])
	}
	if len(repo.Saved) != 1 || repo.Saved[0].ExpiresAt() == nil {
		t.Fatalf("expiry not persisted: %+v", repo.Saved)
	}
}

// TestCreateRejectsPastExpiry pins the future-only rule for expires_at.
func TestCreateRejectsPastExpiry(t *testing.T) {
	repo := &kit.FakeRepository{}
	gen := &kit.FakeCodeGenerator{Codes: []string{"z"}}
	srv, _ := server(t, repo, gen, &kit.RecordingFinder{}, kit.NewFakeCache(), "https://sho.rt")

	resp, m := postJSON(t, srv, `{"url":"https://example.com/a","expires_at":"2020-01-01T00:00:00Z"}`)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422 (body %v)", resp.StatusCode, m)
	}
	if m["detail"] != "expires_at must be an RFC3339 timestamp in the future" {
		t.Fatalf("detail = %v", m["detail"])
	}
	if len(repo.Saved) != 0 {
		t.Fatalf("rejected expiry persisted %d urls, want 0", len(repo.Saved))
	}
}

// TestRedirectExpiredLinkIsGone pins the expired lifecycle outcome: 410 gone
// with the link-expired problem type.
func TestRedirectExpiredLinkIsGone(t *testing.T) {
	past := time.Now().Add(-time.Hour)
	finder := (&kit.RecordingFinder{}).SolvedExpiring("abc", "https://example.com/t", &past)
	srv, _ := server(t, &kit.FakeRepository{}, &kit.FakeCodeGenerator{Codes: []string{"z"}}, finder, kit.NewFakeCache(), "https://sho.rt")

	resp, err := http.Get(srv.URL + "/abc")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusGone {
		t.Fatalf("status = %d, want 410", resp.StatusCode)
	}
	m := map[string]any{}
	b, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(b, &m)
	if m["type"] != presenterType("link-expired") {
		t.Fatalf("type = %v, want link-expired", m["type"])
	}
}

// TestRedirectNotYetExpiredServes pins that a future expiry still redirects.
func TestRedirectNotYetExpiredServes(t *testing.T) {
	future := time.Now().Add(time.Hour)
	finder := (&kit.RecordingFinder{}).SolvedExpiring("abc", "https://example.com/t", &future)
	srv, _ := server(t, &kit.FakeRepository{}, &kit.FakeCodeGenerator{Codes: []string{"z"}}, finder, kit.NewFakeCache(), "https://sho.rt")

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(srv.URL + "/abc")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMovedPermanently {
		t.Fatalf("status = %d, want 301", resp.StatusCode)
	}
}

// TestExpiredCacheHitNeverServes pins the cache safety rule: a cached entry
// whose link expiry passed is never served, and no finder lookup runs.
func TestExpiredCacheHitNeverServes(t *testing.T) {
	cache := kit.NewFakeCache()
	past := time.Now().Add(-time.Hour)
	cache.PrimeEntry("abc", kit.Entry{LongURL: "https://example.com/t", ExpiresAt: &past})
	finder := &kit.RecordingFinder{}
	srv, _ := server(t, &kit.FakeRepository{}, &kit.FakeCodeGenerator{Codes: []string{"z"}}, finder, cache, "https://sho.rt")

	resp, err := http.Get(srv.URL + "/abc")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusGone {
		t.Fatalf("status = %d, want 410 from the expired cache entry", resp.StatusCode)
	}
	if len(finder.Lookups) != 0 {
		t.Fatalf("expired cache hit leaked into %d finder lookups", len(finder.Lookups))
	}
}

// TestDisabledCodeIsNotFound pins the disabled filter before the read path:
// a disabled link resolves as not found (the finder models it as no row).
func TestDisabledCodeIsNotFound(t *testing.T) {
	finder := &kit.RecordingFinder{}
	srv, _ := server(t, &kit.FakeRepository{}, &kit.FakeCodeGenerator{Codes: []string{"z"}}, finder, kit.NewFakeCache(), "https://sho.rt")

	resp, err := http.Get(srv.URL + "/abc")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 for a disabled code", resp.StatusCode)
	}
}

// TestCachePutCarriesExpiry pins that a resolved expiring link is cached with
// its expiry metadata, not as a bare string.
func TestCachePutCarriesExpiry(t *testing.T) {
	cache := kit.NewFakeCache()
	exp := time.Now().Add(24 * time.Hour)
	finder := (&kit.RecordingFinder{}).SolvedExpiring("abc", "https://example.com/t", &exp)
	srv, _ := server(t, &kit.FakeRepository{}, &kit.FakeCodeGenerator{Codes: []string{"z"}}, finder, cache, "https://sho.rt")

	resp, err := http.Get(srv.URL + "/abc")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	entry, ok := cache.EntryOf("abc")
	if !ok {
		t.Fatal("resolved expiring link was not cached")
	}
	if entry.LongURL != "https://example.com/t" {
		t.Fatalf("cached long url = %q", entry.LongURL)
	}
	if entry.ExpiresAt == nil {
		t.Fatal("cached entry lost its expiry")
	}
	if entry.ExpiresAt.Unix() != exp.Unix() {
		t.Fatalf("cached expiry = %v, want %v", entry.ExpiresAt, exp)
	}
}

func presenterType(slug string) string {
	return "https://alvaromartinez0713.github.io/urlshortener/problems/" + slug
}

// postJSONWithHeader posts a JSON body with one Authorization header value.
func postJSONWithHeader(t *testing.T, srv *httptest.Server, body, authorization string) (*http.Response, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/shorten", strings.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", authorization)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /shorten: %v", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return resp, m
}

// noFollowGet issues a GET that stops at the first response.
func noFollowGet(t *testing.T, url string) (*http.Response, error) {
	t.Helper()
	return (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Get(url)
}
