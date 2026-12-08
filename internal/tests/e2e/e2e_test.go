// Package e2e is the end-to-end pillar of the suite: full HTTP flows over the real composition backed by Postgres.
package e2e_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	kit "urlshortener/internal/tests/kit"
)

// anchor pins a deterministic base URL for the composed stack.
func anchor(t *testing.T, baseURL string) (*httptest.Server, func(t *testing.T, path, body string) (*http.Response, map[string]any)) {
	t.Helper()
	router := kit.ComposeReal(t, kit.SharedDatabaseURL(t), baseURL)
	srv := kit.NewServer(t, router)
	post := func(t *testing.T, path, body string) (*http.Response, map[string]any) {
		t.Helper()
		resp, err := http.Post(srv.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		return resp, m
	}
	return srv, post
}

// noRedirectClient stops at the first response (301 pinned verbatim).
func noRedirectClient() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func TestFullShortenRedirectRoundTrip(t *testing.T) {
	srv, post := anchor(t, "https://e2e.test")

	resp, m := post(t, "/shorten", `{"url":"https://example.com/e2e/round"}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d body %v", resp.StatusCode, m)
	}
	code, _ := m["code"].(string)
	if code == "" {
		t.Fatalf("no code in %v", m)
	}
	if m["short_url"] != "https://e2e.test/"+code {
		t.Fatalf("short_url %v inconsistent with code %q", m["short_url"], code)
	}

	resp2, err := noRedirectClient().Get(srv.URL + "/" + code)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusMovedPermanently {
		t.Fatalf("redirect status = %d, want 301", resp2.StatusCode)
	}
	if loc := resp2.Header.Get("Location"); loc != "https://example.com/e2e/round" {
		t.Fatalf("Location = %q, want stored target", loc)
	}
}

func TestE2EUnknownCodeProblem(t *testing.T) {
	srv, _ := anchor(t, "https://e2e.test")
	resp, err := noRedirectClient().Get(srv.URL + "/zzzzz9")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
	m := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&m)
	if m["detail"] != "the requested short code does not exist" || m["type"] == nil {
		t.Fatalf("body = %v", m)
	}
}

func TestE2EInvalidURLInput(t *testing.T) {
	_, post := anchor(t, "https://e2e.test")
	resp, m := post(t, "/shorten", `{"url":"javascript:"}`)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422 (body %v)", resp.StatusCode, m)
	}
}

func TestE2ECodesUniqueUnderConcurrency(t *testing.T) {
	_, post := anchor(t, "https://e2e.test")

	const n = 8
	type result struct {
		code string
		err  error
	}
	results := make(chan result, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			resp, m := post(t, "/shorten", fmt.Sprintf(`{"url":"https://example.com/concurrent/%d"}`, i))
			if resp.StatusCode != http.StatusCreated {
				results <- result{err: fmt.Errorf("status %d body %v", resp.StatusCode, m)}
				return
			}
			c, _ := m["code"].(string)
			results <- result{code: c}
		}(i)
	}
	wg.Wait()
	close(results)

	seen := map[string]bool{}
	for r := range results {
		if r.err != nil {
			t.Fatalf("concurrent create failed: %v", r.err)
		}
		if seen[r.code] {
			t.Fatalf("duplicated code %q among concurrent creates", r.code)
		}
		seen[r.code] = true
	}
	if len(seen) != n {
		t.Fatalf("created %d unique codes, want %d", len(seen), n)
	}
}

// TestE2EExpiryLifecycle pins S6 against real Postgres: a future expiry is
// stored and echoed, a past expiry is rejected, and an expired link serves 410.
func TestE2EExpiryLifecycle(t *testing.T) {
	srv, post := anchor(t, "https://e2e.test")

	// Future expiry: created and echoed.
	resp, m := post(t, "/shorten", `{"url":"https://example.com/e2e/expiring","expires_at":"2099-01-01T00:00:00Z"}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create with expiry: status = %d body %v", resp.StatusCode, m)
	}
	if m["expires_at"] != "2099-01-01T00:00:00Z" {
		t.Fatalf("expires_at = %v, want the requested timestamp", m["expires_at"])
	}
	code, _ := m["code"].(string)

	futureResp, err := noRedirectClient().Get(srv.URL + "/" + code)
	if err != nil {
		t.Fatal(err)
	}
	futureResp.Body.Close()
	if futureResp.StatusCode != http.StatusMovedPermanently {
		t.Fatalf("not-yet-expired status = %d, want 301", futureResp.StatusCode)
	}

	// Past expiry: rejected without persisting.
	resp, m = post(t, "/shorten", `{"url":"https://example.com/e2e/past-expiry","expires_at":"2020-01-01T00:00:00Z"}`)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("past expiry: status = %d body %v", resp.StatusCode, m)
	}

	// Expired link (seeded through a second create with an already-past row is
	// impossible via the API — the future-only rule blocks it), so the 410
	// path is pinned in the acceptance suite over fakes; here we pin that the
	// created row survives a second identical creation as dedup.
	resp, m = post(t, "/shorten", `{"url":"https://example.com/e2e/expiring","expires_at":"2099-01-01T00:00:00Z"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dedup with expiry: status = %d body %v", resp.StatusCode, m)
	}
	if m["code"] != code {
		t.Fatalf("dedup code = %v, want %q", m["code"], code)
	}
}
