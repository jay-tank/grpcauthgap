package main

import (
	"testing"
)

func mustCheck(t *testing.T, path string) []Finding {
	t.Helper()
	goFiles, err := CollectGoFiles(path)
	if err != nil {
		t.Fatalf("CollectGoFiles(%q): %v", path, err)
	}
	parsed, err := ParseFiles(goFiles)
	if err != nil {
		t.Fatalf("ParseFiles: %v", err)
	}
	return CheckFiles(parsed)
}

func TestGA001_NoInterceptorAtAll(t *testing.T) {
	findings := mustCheck(t, "testdata/ga001-no-interceptor.go")
	if len(findings) != 1 {
		t.Fatalf("expected 1 finding, got %d: %+v", len(findings), findings)
	}
	if findings[0].Code != "GA001" {
		t.Errorf("expected GA001, got %s", findings[0].Code)
	}
	if findings[0].Severity != Blocker {
		t.Errorf("expected Blocker severity, got %s", findings[0].Severity)
	}
}

func TestClean_WithUnaryInterceptor(t *testing.T) {
	findings := mustCheck(t, "testdata/clean-with-interceptor.go")
	if len(findings) != 0 {
		t.Fatalf("expected 0 findings, got %d: %+v", len(findings), findings)
	}
}

func TestGA002_MethodNameBypass(t *testing.T) {
	findings := mustCheck(t, "testdata/ga002-method-bypass.go")
	if len(findings) != 1 {
		t.Fatalf("expected 1 finding, got %d: %+v", len(findings), findings)
	}
	if findings[0].Code != "GA002" {
		t.Errorf("expected GA002, got %s", findings[0].Code)
	}
	if findings[0].Severity != Warning {
		t.Errorf("expected Warning severity, got %s", findings[0].Severity)
	}
}

func TestClean_MultiServiceChained(t *testing.T) {
	findings := mustCheck(t, "testdata/clean-multi-service.go")
	if len(findings) != 0 {
		t.Fatalf("expected 0 findings, got %d: %+v", len(findings), findings)
	}
}

func TestUnknownOption_NotFlaggedAsGA001(t *testing.T) {
	findings := mustCheck(t, "testdata/unknown-option-not-flagged.go")
	for _, f := range findings {
		if f.Code == "GA001" {
			t.Fatalf("unknown option should not trigger GA001, got: %+v", f)
		}
	}
}

func TestNoRegisteredService_NoFindingEvenWithoutInterceptor(t *testing.T) {
	src := `package example

import "google.golang.org/grpc"

func newBareServer() *grpc.Server {
	return grpc.NewServer()
}
`
	findings := checkSource(t, src)
	if len(findings) != 0 {
		t.Fatalf("expected 0 findings when no service is registered, got %+v", findings)
	}
}

func TestFileWithoutGRPCImport_Skipped(t *testing.T) {
	src := `package example

func NewServer() string { return "not grpc" }
`
	findings := checkSource(t, src)
	if len(findings) != 0 {
		t.Fatalf("expected 0 findings for a file that doesn't import grpc, got %+v", findings)
	}
}

func TestChainStreamInterceptor_CountsAsPresent(t *testing.T) {
	src := `package example

import "google.golang.org/grpc"

func auth(srv interface{}, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	return handler(srv, ss)
}

func RegisterThingServer(s *grpc.Server, impl interface{}) {}

func startServer() {
	s := grpc.NewServer(grpc.ChainStreamInterceptor(auth))
	RegisterThingServer(s, nil)
}
`
	findings := checkSource(t, src)
	for _, f := range findings {
		if f.Code == "GA001" {
			t.Fatalf("ChainStreamInterceptor should count as a present interceptor, got %+v", f)
		}
	}
}

func TestIfFullMethodBypass_FlagsGA002(t *testing.T) {
	src := `package example

import "google.golang.org/grpc"

func auth(ctx interface{}, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	if info.FullMethod == "/svc/Health" {
		return handler(ctx, req)
	}
	return handler(ctx, req)
}

func RegisterSvcServer(s *grpc.Server, impl interface{}) {}

func startServer() {
	s := grpc.NewServer(grpc.UnaryInterceptor(auth))
	RegisterSvcServer(s, nil)
}
`
	findings := checkSource(t, src)
	found := false
	for _, f := range findings {
		if f.Code == "GA002" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected a GA002 finding, got %+v", findings)
	}
}

func TestAliasedGRPCImport_StillDetected(t *testing.T) {
	src := `package example

import g "google.golang.org/grpc"

func RegisterSvcServer(s *g.Server, impl interface{}) {}

func startServer() {
	s := g.NewServer()
	RegisterSvcServer(s, nil)
}
`
	findings := checkSource(t, src)
	if len(findings) != 1 || findings[0].Code != "GA001" {
		t.Fatalf("expected 1 GA001 finding with an aliased import, got %+v", findings)
	}
}
