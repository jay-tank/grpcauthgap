package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRenderText_NoFindings(t *testing.T) {
	got := RenderText(nil)
	if !strings.Contains(got, "No gRPC auth-interceptor gaps found.") {
		t.Errorf("unexpected output: %q", got)
	}
}

func TestRenderText_WithFindings(t *testing.T) {
	findings := []Finding{
		{Code: "GA001", Severity: Blocker, Message: "no interceptor", File: "a.go", Line: 5},
	}
	got := RenderText(findings)
	if !strings.Contains(got, "GA001") || !strings.Contains(got, "a.go:5") {
		t.Errorf("unexpected output: %q", got)
	}
}

func TestRenderJSON_EmptyIsArray(t *testing.T) {
	got, err := RenderJSON(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var decoded []Finding
	if err := json.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("output is not valid JSON array: %v (%s)", err, got)
	}
	if len(decoded) != 0 {
		t.Errorf("expected empty array, got %d elements", len(decoded))
	}
}

func TestRenderJSON_RoundTrips(t *testing.T) {
	findings := []Finding{
		{Code: "GA002", Severity: Warning, Message: "bypass", File: "b.go", Line: 10, Object: "auth"},
	}
	got, err := RenderJSON(findings)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var decoded []Finding
	if err := json.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if len(decoded) != 1 || decoded[0].Code != "GA002" {
		t.Fatalf("unexpected decoded findings: %+v", decoded)
	}
}

func TestSortFindings_Deterministic(t *testing.T) {
	findings := []Finding{
		{Code: "GA002", File: "b.go", Line: 2},
		{Code: "GA001", File: "a.go", Line: 5},
		{Code: "GA001", File: "a.go", Line: 1},
	}
	sortFindings(findings)
	if findings[0].File != "a.go" || findings[0].Line != 1 {
		t.Fatalf("unexpected sort order: %+v", findings)
	}
	if findings[1].File != "a.go" || findings[1].Line != 5 {
		t.Fatalf("unexpected sort order: %+v", findings)
	}
	if findings[2].File != "b.go" {
		t.Fatalf("unexpected sort order: %+v", findings)
	}
}
