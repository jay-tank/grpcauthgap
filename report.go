package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// sortFindings orders findings deterministically by file, then line, then
// code, so text and JSON output never depend on AST-walk iteration order.
func sortFindings(findings []Finding) {
	sort.Slice(findings, func(i, j int) bool {
		a, b := findings[i], findings[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Code < b.Code
	})
}

// RenderText formats findings for a human reading a terminal.
func RenderText(findings []Finding) string {
	sortFindings(findings)

	if len(findings) == 0 {
		return "No gRPC auth-interceptor gaps found."
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Found %d gRPC auth-interceptor gap(s):\n\n", len(findings))
	for _, f := range findings {
		fmt.Fprintf(&b, "  [%s] (%s) %s:%d: %s\n", f.Code, f.Severity, f.File, f.Line, f.Message)
	}
	return b.String()
}

// RenderJSON formats findings as an indented JSON array for CI/tooling use.
func RenderJSON(findings []Finding) (string, error) {
	sortFindings(findings)

	if findings == nil {
		findings = []Finding{}
	}
	out, err := json.MarshalIndent(findings, "", "  ")
	if err != nil {
		return "", fmt.Errorf("rendering findings as JSON: %w", err)
	}
	return string(out), nil
}
