package main

import (
	"os"
	"path/filepath"
	"testing"
)

// checkSource writes src to a temp .go file and runs the full check
// pipeline against it, for tests that want an inline fixture rather than a
// file under testdata/.
func checkSource(t *testing.T, src string) []Finding {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "server.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatalf("writing temp source: %v", err)
	}
	goFiles, err := CollectGoFiles(path)
	if err != nil {
		t.Fatalf("CollectGoFiles: %v", err)
	}
	parsed, err := ParseFiles(goFiles)
	if err != nil {
		t.Fatalf("ParseFiles: %v", err)
	}
	return CheckFiles(parsed)
}

func TestCollectGoFiles_SingleFile(t *testing.T) {
	files, err := CollectGoFiles("testdata/ga001-no-interceptor.go")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}
}

func TestCollectGoFiles_Directory(t *testing.T) {
	files, err := CollectGoFiles("testdata")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(files) < 4 {
		t.Fatalf("expected at least 4 files under testdata, got %d", len(files))
	}
	for _, f := range files {
		if filepath.Ext(f) != ".go" {
			t.Errorf("non-.go file returned: %s", f)
		}
	}
}

func TestCollectGoFiles_MissingPath(t *testing.T) {
	if _, err := CollectGoFiles("testdata/does-not-exist.go"); err == nil {
		t.Fatal("expected an error for a missing path")
	}
}

func TestCollectGoFiles_EmptyDir(t *testing.T) {
	dir := t.TempDir()
	if _, err := CollectGoFiles(dir); err == nil {
		t.Fatal("expected an error for a directory with no Go files")
	}
}

func TestParseFiles_ParseError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.go")
	if err := os.WriteFile(path, []byte("package example\nfunc ( {"), 0o644); err != nil {
		t.Fatalf("writing temp source: %v", err)
	}
	if _, err := ParseFiles([]string{path}); err == nil {
		t.Fatal("expected a parse error")
	}
}

func TestGRPCAlias_DefaultAndAliasedAndAbsent(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"default", "package p\nimport \"google.golang.org/grpc\"\n", "grpc"},
		{"aliased", "package p\nimport g \"google.golang.org/grpc\"\n", "g"},
		{"blank", "package p\nimport _ \"google.golang.org/grpc\"\n", ""},
		{"absent", "package p\n", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "f.go")
			if err := os.WriteFile(path, []byte(tc.src), 0o644); err != nil {
				t.Fatalf("writing temp source: %v", err)
			}
			parsed, err := ParseFiles([]string{path})
			if err != nil {
				t.Fatalf("ParseFiles: %v", err)
			}
			if got := parsed[0].GRPCAlias; got != tc.want {
				t.Errorf("GRPCAlias = %q, want %q", got, tc.want)
			}
		})
	}
}
