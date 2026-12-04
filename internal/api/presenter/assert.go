package presenter

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

// AssertProblem asserts the response is an RFC 9457 problem document with the wanted status and type.
func AssertProblem(t testing.TB, rec *httptest.ResponseRecorder, wantStatus int, wantType string) {
	t.Helper()
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", got)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %v (%q)", err, rec.Body.String())
	}
	if body["type"] != wantType {
		t.Errorf("body[type] = %v, want %q", body["type"], wantType)
	}
	if wantTitle := (Problem{Status: wantStatus}).Title(); body["title"] != wantTitle {
		t.Errorf("body[title] = %v, want %q", body["title"], wantTitle)
	}
	if body["status"] != float64(wantStatus) {
		t.Errorf("body[status] = %v, want %d", body["status"], wantStatus)
	}
	if detail, ok := body["detail"].(string); !ok || detail == "" {
		t.Errorf("body[detail] = %v, want a non-empty RFC 9457 detail", body["detail"])
	}
}
