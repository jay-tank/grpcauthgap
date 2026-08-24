package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

// ParsedFile pairs a parsed AST file with the fset needed to resolve
// positions, plus the local identifier the file uses to refer to the
// "google.golang.org/grpc" package (empty if the file doesn't import it).
type ParsedFile struct {
	Path      string
	Fset      *token.FileSet
	File      *ast.File
	GRPCAlias string
}

// CollectGoFiles returns every *.go file under path (path itself if it is a
// single file), skipping _test.go files, sorted for deterministic output.
func CollectGoFiles(path string) ([]string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("resolving path: %w", err)
	}

	var files []string
	if !info.IsDir() {
		if !strings.HasSuffix(path, ".go") {
			return nil, fmt.Errorf("%s is not a Go source file", path)
		}
		return []string{path}, nil
	}

	err = filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walking %s: %w", path, err)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no Go source files found under %s", path)
	}
	return files, nil
}

// ParseFiles parses each file into a ParsedFile, resolving the local alias
// used for "google.golang.org/grpc" in that file (if any).
func ParseFiles(paths []string) ([]*ParsedFile, error) {
	var out []*ParsedFile
	for _, p := range paths {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, p, nil, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("parsing %s: %w", p, err)
		}
		out = append(out, &ParsedFile{
			Path:      p,
			Fset:      fset,
			File:      f,
			GRPCAlias: grpcAlias(f),
		})
	}
	return out, nil
}

// grpcAlias returns the local identifier a file uses for the
// "google.golang.org/grpc" package: its explicit alias if given, "grpc"
// otherwise, or "" if the file doesn't import it at all.
func grpcAlias(f *ast.File) string {
	for _, imp := range f.Imports {
		path := strings.Trim(imp.Path.Value, `"`)
		if path != "google.golang.org/grpc" {
			continue
		}
		if imp.Name != nil {
			if imp.Name.Name == "_" {
				return ""
			}
			return imp.Name.Name
		}
		return "grpc"
	}
	return ""
}
