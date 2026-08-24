package main

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRun_UsageError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("expected exit 2, got %d", code)
	}
}

func TestRun_MissingFile(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"check", "testdata/does-not-exist.go"}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("expected exit 2, got %d", code)
	}
}

func TestRun_GA001ExitsOne(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"check", "testdata/ga001-no-interceptor.go"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("expected exit 1, got %d (stdout=%s stderr=%s)", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "GA001") {
		t.Errorf("expected GA001 in output: %s", stdout.String())
	}
}

func TestRun_CleanExitsZero(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"check", "testdata/clean-with-interceptor.go"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (stdout=%s stderr=%s)", code, stdout.String(), stderr.String())
	}
}

func TestRun_GA002ExitsZeroWithoutStrict(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"check", "testdata/ga002-method-bypass.go"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit 0 (warning-only), got %d", code)
	}
	if !strings.Contains(stdout.String(), "GA002") {
		t.Errorf("expected GA002 in output: %s", stdout.String())
	}
}

func TestRun_GA002ExitsOneWithStrict(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"check", "testdata/ga002-method-bypass.go", "--strict"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("expected exit 1 with --strict, got %d", code)
	}
}

func TestRun_JSONOutput(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"check", "testdata/ga001-no-interceptor.go", "--json"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("expected exit 1, got %d", code)
	}
	if !strings.HasPrefix(strings.TrimSpace(stdout.String()), "[") {
		t.Errorf("expected JSON array output, got: %s", stdout.String())
	}
}

func TestRun_DirectoryTarget(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"check", "testdata"}, &stdout, &stderr)
	// testdata as a whole contains a GA001 fixture, so this must be a blocker.
	if code != 1 {
		t.Fatalf("expected exit 1 scanning the whole testdata dir, got %d (stderr=%s)", code, stderr.String())
	}
}

// TestIntegration_RealBinary builds the actual grpcauthgap binary and runs
// it as a subprocess against the real fixtures, exercising the full CLI
// path (argument parsing, process exit codes, real stdout) rather than
// calling run() in-process.
func TestIntegration_RealBinary(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in -short mode")
	}

	dir := t.TempDir()
	binPath := filepath.Join(dir, "grpcauthgap")
	if runtime.GOOS == "windows" {
		binPath += ".exe"
	}

	build := exec.Command("go", "build", "-o", binPath, ".")
	build.Env = append(build.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building binary: %v\n%s", err, out)
	}

	cases := []struct {
		name     string
		args     []string
		wantCode int
		wantSub  string
	}{
		{"ga001", []string{"check", "testdata/ga001-no-interceptor.go"}, 1, "GA001"},
		{"clean", []string{"check", "testdata/clean-with-interceptor.go"}, 0, "No gRPC auth-interceptor gaps found."},
		{"ga002-warn", []string{"check", "testdata/ga002-method-bypass.go"}, 0, "GA002"},
		{"ga002-strict", []string{"check", "testdata/ga002-method-bypass.go", "--strict"}, 1, "GA002"},
		{"multi-clean", []string{"check", "testdata/clean-multi-service.go"}, 0, "No gRPC auth-interceptor gaps found."},
		{"json", []string{"check", "testdata/ga001-no-interceptor.go", "--json"}, 1, `"code": "GA001"`},
		{"usage", []string{}, 2, "usage:"},
		{"missing", []string{"check", "nope.go"}, 2, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(binPath, tc.args...)
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			err := cmd.Run()

			gotCode := 0
			if exitErr, ok := err.(*exec.ExitError); ok {
				gotCode = exitErr.ExitCode()
			} else if err != nil {
				t.Fatalf("running binary: %v", err)
			}

			if gotCode != tc.wantCode {
				t.Fatalf("exit code = %d, want %d (stdout=%s stderr=%s)", gotCode, tc.wantCode, stdout.String(), stderr.String())
			}
			combined := stdout.String() + stderr.String()
			if tc.wantSub != "" && !strings.Contains(combined, tc.wantSub) {
				t.Errorf("expected output to contain %q, got: %s", tc.wantSub, combined)
			}
		})
	}
}
