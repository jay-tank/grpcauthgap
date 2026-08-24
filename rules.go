package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"sort"
)

// interceptorOptionNames are the grpc.ServerOption constructors that install
// a unary or stream interceptor on a grpc.NewServer call.
var interceptorOptionNames = map[string]bool{
	"UnaryInterceptor":       true,
	"StreamInterceptor":      true,
	"ChainUnaryInterceptor":  true,
	"ChainStreamInterceptor": true,
}

// newServerCall describes one grpc.NewServer(...) call site found in a file.
type newServerCall struct {
	file    string
	line    int
	varName string // "" if the result isn't bound to a plain identifier
	call    *ast.CallExpr

	hasInterceptorOption bool       // a recognized interceptor option is present
	hasUnknownOption     bool       // an option we can't classify (e.g. a bare variable) is present
	interceptorFuncs     []ast.Expr // the interceptor arguments themselves, for GA002
}

// registerCall describes one Register<Service>Server(server, impl) call site.
type registerCall struct {
	file        string
	line        int
	serverVar   string
	serviceName string
}

// CheckFiles runs grpcauthgap's v0.1 checks (GA001, GA002) across the given
// parsed files and returns every Finding, sorted for deterministic output.
func CheckFiles(files []*ParsedFile) []Finding {
	// Collect every named func declaration across all files, keyed by name,
	// so GA002 can resolve an interceptor passed by identifier back to its
	// body when it's declared in one of the files under analysis (same
	// package, best-effort — see DETAILS.md for the documented limitation).
	funcDecls := map[string]*ast.FuncDecl{}
	for _, pf := range files {
		for _, decl := range pf.File.Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok && fd.Recv == nil {
				funcDecls[fd.Name.Name] = fd
			}
		}
	}

	var findings []Finding
	for _, pf := range files {
		if pf.GRPCAlias == "" {
			continue
		}

		servers := findNewServerCalls(pf)
		registers := findRegisterCalls(pf, servers)

		for _, s := range servers {
			registeredHere := registers[s.varName]
			// If there's exactly one grpc.NewServer call in the file,
			// associate every Register*Server call in the file with it even
			// when variable-name matching didn't line up (e.g. the register
			// call uses a different local alias for the same server).
			if len(servers) == 1 {
				var all []registerCall
				for _, rs := range registers {
					all = append(all, rs...)
				}
				registeredHere = all
			}

			if len(registeredHere) == 0 {
				// No service registered on this server: nothing is exposed,
				// so there's nothing to flag regardless of interceptor state.
				continue
			}

			if !s.hasInterceptorOption && !s.hasUnknownOption {
				var names []string
				for _, r := range registeredHere {
					names = append(names, r.serviceName)
				}
				sort.Strings(names)
				findings = append(findings, Finding{
					Code:     "GA001",
					Severity: Blocker,
					File:     s.file,
					Line:     s.line,
					Object:   fmt.Sprintf("grpc.NewServer at %s:%d", s.file, s.line),
					Message: fmt.Sprintf(
						"grpc.NewServer has no UnaryInterceptor/StreamInterceptor/"+
							"ChainUnaryInterceptor/ChainStreamInterceptor option, and "+
							"%s registered with zero authentication",
						describeServices(names),
					),
				})
				continue
			}

			if s.hasInterceptorOption {
				findings = append(findings, checkInterceptorBypass(pf, s, funcDecls)...)
			}
		}
	}

	sortFindings(findings)
	return findings
}

func describeServices(names []string) string {
	switch len(names) {
	case 0:
		return "a service is"
	case 1:
		return fmt.Sprintf("service %q is", names[0])
	default:
		return fmt.Sprintf("%d services are", len(names))
	}
}

// findNewServerCalls walks a file for grpc.NewServer(...) call sites.
func findNewServerCalls(pf *ParsedFile) []*newServerCall {
	var out []*newServerCall

	ast.Inspect(pf.File, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		pkgIdent, ok := sel.X.(*ast.Ident)
		if !ok || pkgIdent.Name != pf.GRPCAlias || sel.Sel.Name != "NewServer" {
			return true
		}

		s := &newServerCall{
			file: pf.Path,
			line: pf.Fset.Position(call.Pos()).Line,
			call: call,
		}
		for _, arg := range call.Args {
			classifyServerOption(pf, arg, s)
		}
		out = append(out, s)
		return true
	})

	// Match each NewServer call to the identifier it's assigned to, if any
	// (":=" or "=" with a single-identifier LHS in the same statement list).
	ast.Inspect(pf.File, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok || len(assign.Rhs) != 1 || len(assign.Lhs) != 1 {
			return true
		}
		call, ok := assign.Rhs[0].(*ast.CallExpr)
		if !ok {
			return true
		}
		lhsIdent, ok := assign.Lhs[0].(*ast.Ident)
		if !ok {
			return true
		}
		for _, s := range out {
			if s.call == call {
				s.varName = lhsIdent.Name
			}
		}
		return true
	})

	return out
}

// classifyServerOption inspects one argument to grpc.NewServer and records
// whether it's a recognized interceptor option, a recognized-but-unrelated
// option (e.g. grpc.Creds(...)), or an unresolvable expression (a bare
// variable) that v0.1 conservatively treats as "possibly an interceptor" to
// avoid a false-positive GA001 — see DETAILS.md's documented limitation.
func classifyServerOption(pf *ParsedFile, arg ast.Expr, s *newServerCall) {
	call, ok := arg.(*ast.CallExpr)
	if !ok {
		// Not a call at all (e.g. a bare identifier holding a pre-built
		// grpc.ServerOption from another package/function): we cannot tell
		// what it is, so we don't claim there's no interceptor.
		s.hasUnknownOption = true
		return
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		s.hasUnknownOption = true
		return
	}
	pkgIdent, ok := sel.X.(*ast.Ident)
	if !ok || pkgIdent.Name != pf.GRPCAlias {
		// A call, but not a direct grpc.Xxx(...) call (e.g. a helper
		// function returning a ServerOption) — same reasoning as above.
		s.hasUnknownOption = true
		return
	}
	if interceptorOptionNames[sel.Sel.Name] {
		s.hasInterceptorOption = true
		s.interceptorFuncs = append(s.interceptorFuncs, call.Args...)
		return
	}
	// A recognized grpc.* option that is definitively not an interceptor
	// (grpc.Creds, grpc.MaxRecvMsgSize, ...): contributes nothing either way.
}

// findRegisterCalls walks a file for Register<Service>Server(server, impl)
// call sites, keyed by the identifier name of the server argument.
func findRegisterCalls(pf *ParsedFile, servers []*newServerCall) map[string][]registerCall {
	out := map[string][]registerCall{}

	ast.Inspect(pf.File, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 {
			return true
		}
		var fname string
		switch fn := call.Fun.(type) {
		case *ast.Ident:
			fname = fn.Name
		case *ast.SelectorExpr:
			fname = fn.Sel.Name
		default:
			return true
		}
		if !isRegisterServerName(fname) {
			return true
		}
		serverIdent, ok := call.Args[0].(*ast.Ident)
		if !ok {
			return true
		}
		out[serverIdent.Name] = append(out[serverIdent.Name], registerCall{
			file:        pf.Path,
			line:        pf.Fset.Position(call.Pos()).Line,
			serverVar:   serverIdent.Name,
			serviceName: fname,
		})
		return true
	})

	return out
}

// isRegisterServerName recognizes the generated Register<Name>Server shape
// without needing to know any specific service name: it must start with
// "Register" and end with "Server", with something in between.
func isRegisterServerName(name string) bool {
	const prefix, suffix = "Register", "Server"
	return len(name) > len(prefix)+len(suffix) &&
		name[:len(prefix)] == prefix &&
		name[len(name)-len(suffix):] == suffix
}

// checkInterceptorBypass implements GA002: an interceptor is present, but
// its body (resolved best-effort, same-file/package only) contains a
// visible switch/if on info.FullMethod that looks like a per-method bypass.
func checkInterceptorBypass(pf *ParsedFile, s *newServerCall, funcDecls map[string]*ast.FuncDecl) []Finding {
	var findings []Finding
	seen := map[*ast.FuncDecl]bool{}

	for _, arg := range s.interceptorFuncs {
		var body *ast.BlockStmt
		var name string
		switch v := arg.(type) {
		case *ast.FuncLit:
			body = v.Body
			name = "an inline interceptor function"
		case *ast.Ident:
			fd, ok := funcDecls[v.Name]
			if !ok || seen[fd] {
				continue
			}
			seen[fd] = true
			body = fd.Body
			name = fmt.Sprintf("interceptor function %q", v.Name)
		default:
			// A selector (pkg.Func) or anything else we can't resolve to a
			// body in the files under analysis: nothing to inspect. This is
			// the documented cross-package resolution limitation.
			continue
		}
		if body == nil {
			continue
		}

		if line, method := findFullMethodBypass(pf.Fset, body); line != 0 {
			findings = append(findings, Finding{
				Code:     "GA002",
				Severity: Warning,
				File:     pf.Path,
				Line:     line,
				Object:   name,
				Message: fmt.Sprintf(
					"%s on the grpc.NewServer at %s:%d contains a method-name bypass "+
						"check (%s) — verify this exemption is intentional and documented, "+
						"not an accidental or overly broad auth skip",
					name, pf.Path, s.line, method,
				),
			})
		}
	}

	return findings
}

// findFullMethodBypass looks for a switch on info.FullMethod (or any
// selector ending in .FullMethod) or an if-condition comparing a
// .FullMethod selector with ==, anywhere in the given function body. It
// returns the line of the first match and a short description, or (0, "")
// if none is found.
func findFullMethodBypass(fset *token.FileSet, body *ast.BlockStmt) (int, string) {
	line := 0
	desc := ""

	ast.Inspect(body, func(n ast.Node) bool {
		if line != 0 {
			return false
		}
		switch stmt := n.(type) {
		case *ast.SwitchStmt:
			if isFullMethodExpr(stmt.Tag) {
				line = fset.Position(stmt.Pos()).Line
				desc = "switch on FullMethod"
				return false
			}
		case *ast.IfStmt:
			if bin, ok := stmt.Cond.(*ast.BinaryExpr); ok && bin.Op == token.EQL {
				if isFullMethodExpr(bin.X) || isFullMethodExpr(bin.Y) {
					line = fset.Position(stmt.Pos()).Line
					desc = "if info.FullMethod == ..."
					return false
				}
			}
		}
		return true
	})

	return line, desc
}

func isFullMethodExpr(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "FullMethod"
}
