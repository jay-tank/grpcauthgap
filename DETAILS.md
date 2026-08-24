# grpcauthgap — Design Details

## Why this exists

Most HTTP frameworks apply auth middleware per-route, in a place that's
visible right next to the route definition — a missing check on a new route
tends to stand out. gRPC's interceptor model is different: authentication is
wired once, at the *server* level, via `grpc.NewServer(grpc.UnaryInterceptor(...))`
or `grpc.ChainUnaryInterceptor(...)`. A new RPC method added to a
`.proto`-generated service requires zero changes to that wiring — the method
"just works" through whatever interceptor chain is already installed, or
through none at all. That means the single most consequential authentication
mistake in a gRPC service — configuring **no interceptor whatsoever** — is
also the easiest one to make invisible: the server compiles, every RPC
responds, and nothing in the code next to a given method signals that it (or
every other method on the same server) has no auth check in front of it.

## What's already searched for and confirmed not to exist

gRPC's own docs, `go-grpc-middleware`, and numerous blog posts
([dev.to/techschoolguru](https://dev.to/techschoolguru/use-grpc-interceptor-for-authorization-with-jwt-1c5h),
[dev.to/davidsbond](https://dev.to/davidsbond/golang-creating-grpc-interceptors-5el5),
the [grpc-go interceptor examples](https://github.com/grpc/grpc-go/tree/master/examples/features/interceptor))
explain *how* to write an auth interceptor, and `google.golang.org/grpc/authz`
and `go-grpc-middleware`'s `interceptors/auth` package are runtime libraries
you install to *add* one. None of that is what `grpcauthgap` does. A search
for a **static analyzer or linter** that flags Go gRPC servers with no auth
interceptor configured at all turned up nothing dedicated — no golangci-lint
analyzer, no standalone CLI. This is a real, confirmed gap, not an
under-searched one: the closest adjacent tooling is `go vet`/`staticcheck`,
neither of which has any gRPC-specific rule, and generic security linters
(`gosec`) don't model gRPC's interceptor-registration shape either.

## Non-overlap with this workspace's other authz-gap packages

Read directly before building this package, to confirm no overlap:

- **`idorguard`** (`php/idorguard`) — Laravel/Eloquent route-model binding:
  flags a controller method receiving a bound Eloquent model with no
  ownership/authorization check on that model, an HTTP-and-Eloquent-specific
  pattern. Nothing to do with gRPC or interceptor registration.
- **`entitlementguard`** (`node/entitlementguard`, read at
  `packages/node/entitlementguard/DETAILS.md`) — checks a caller's
  *declared* coverage of Apple/Google subscription-notification types
  against a documented table. It's about webhook notification-type
  completeness, not authentication, and never touches gRPC.
- **`sessionlock`** (`php/sessionlock`, read at
  `packages/php/sessionlock/DETAILS.md`) — flags PHP's `session_start()`
  file-lock held across a long-running operation. A concurrency footgun in
  PHP's native session handling; unrelated to authentication or gRPC.
- **`dualguard`** (`node/dualguard`, read at
  `packages/node/dualguard/DETAILS.md`) — Node's dual-package (CJS/ESM)
  hazard: a package loaded through both `require` and `import` ending up as
  two independent module instances. A packaging/module-system issue, not an
  authz gap.

None of the four analyze gRPC interceptor wiring, or Go source via AST at
all except `sessionlock` (PHP AST, unrelated language/domain). `grpcauthgap`
is a distinct, gRPC-specific instance of the "missing authz check" family
this workspace has been building out, filling a gap none of the others
touch.

## v0.1 scope

Parsing is done with Go's own standard library — `go/parser` to build an
`*ast.File` per source file and `go/ast.Inspect` to walk it. No external
Go-source-parsing dependency, no shelling out to `gofmt`/`go vet`, and the
module has zero third-party dependencies (see `go.mod`).

### Detecting `grpc.NewServer(...)` and its interceptor options

A file is only analyzed if it imports `google.golang.org/grpc`; the local
identifier used for that import (its explicit alias, or `grpc` by default,
or none if imported as `_`) is resolved once per file and used to recognize
`<alias>.NewServer(...)` and `<alias>.<Option>(...)` call shapes — so an
aliased import (`import g "google.golang.org/grpc"`) is still detected
correctly (`g.NewServer(...)`).

Each argument to a `NewServer` call is classified:

- A direct call to `<alias>.UnaryInterceptor`, `<alias>.StreamInterceptor`,
  `<alias>.ChainUnaryInterceptor`, or `<alias>.ChainStreamInterceptor` is a
  **recognized interceptor option** — its own arguments (the interceptor
  functions themselves) are captured for the GA002 check below.
- A direct call to any other `<alias>.Xxx(...)` (`grpc.Creds(...)`,
  `grpc.MaxRecvMsgSize(...)`, etc.) is a **recognized, unrelated** option —
  it doesn't count as an interceptor, but doesn't trigger GA001 by itself
  either (GA001 only fires when *no* interceptor option is found among *any*
  of the arguments).
- Anything else — a bare identifier holding a pre-built `grpc.ServerOption`
  from a variable or another package/function call, e.g.
  `grpc.NewServer(myInterceptorOpt)` — cannot be classified by inspecting
  its own syntax. **v0.1 conservatively treats this as "possibly an
  interceptor" and does not fire GA001 for it**, to avoid a false positive
  on the common pattern of building server options in a helper. This is a
  deliberate, named trade-off: it means GA001 can under-report (a
  `grpc.NewServer(unrelatedOpaqueOption)` call with *no* real auth
  anywhere still won't be flagged), but it will never *wrongly* claim an
  authenticated server has no interceptor. `GA002`'s bypass detection,
  described below, genuinely cannot see into an opaque variable like this
  either way — there is no body to inspect.

### Detecting service registration

The generated `Register<ServiceName>Server(server, impl)` call shape is
recognized structurally — any call whose function name starts with
`Register` and ends with `Server`, with exactly two arguments — without
needing to know any specific service's name. GA001 only fires when at least
one such call is matched to the `grpc.NewServer(...)` call in question: a
server built but never handed a registered service exposes nothing, so it's
not flagged even with zero interceptors.

**Matching a registration to its server is same-file, and by the variable
name the `NewServer` result was assigned to.** If a file contains exactly
one `grpc.NewServer(...)` call, every `Register*Server` call found in that
file is associated with it regardless of variable-name matching (the common
case: one server, wired up in one function). If a file has more than one
`grpc.NewServer(...)` call, only variable-name matches are associated with
each. Registration calls in a different file or package from the
`NewServer` call they logically belong to are **not** matched — a named,
real limitation (see below).

### GA002: method-name bypass detection in the interceptor body

When an interceptor option **is** present, `grpcauthgap` tries to resolve
the interceptor argument(s) passed to it back to an actual function body:

- A literal function (`grpc.UnaryInterceptor(func(ctx, ...) {...})`) is
  inspected directly.
- An identifier (`grpc.UnaryInterceptor(authInterceptor)`) is resolved by
  looking up a top-level function named `authInterceptor` among **all the
  files passed to the analyzer in this run** (i.e. same package, or
  whatever set of files/directory was given on the command line) — not a
  full cross-package call graph.
- A selector (`grpc.UnaryInterceptor(pkg.AuthInterceptor)`) or any other
  shape that doesn't resolve to a function body in the files under analysis
  is skipped: there is nothing to inspect, and `grpcauthgap` does not
  attempt to follow it into another package. **This is the sharpest named
  limitation** — an interceptor imported from a shared internal auth
  package will never be checked for GA002 bypass logic, because `grpcauthgap`
  never resolves imports outside the files it was pointed at.

Inside a resolved function body, GA002 fires on the first of:

- a `switch` statement whose tag expression is a selector ending in
  `.FullMethod` (the idiomatic `switch info.FullMethod { case "...": ... }`
  shape used to special-case specific RPCs), or
- an `if` statement whose condition is an `==` comparison involving a
  selector ending in `.FullMethod` (`if info.FullMethod == "..."`).

This is a syntactic pattern match, not a proof that the matched branch
actually *skips* the auth check — it's a strong, common tell (this is
exactly how a documented health-check/reflection exemption, or an
undocumented accidental bypass, is normally written), which is why GA002 is
a warning, not a blocker, and why `--strict` exists for teams that want it
to fail CI anyway. A legitimate, deliberately-exempted health check
(`/grpc.health.v1.Health/Check`) will also trigger GA002 — `grpcauthgap`
cannot distinguish "documented and intentional" from "someone forgot to
remove a debug bypass" from syntax alone, and says so plainly here rather
than pretending otherwise.

## Findings

- **GA001** (blocker) — a `grpc.NewServer(...)` call has no
  `UnaryInterceptor`/`StreamInterceptor`/`ChainUnaryInterceptor`/
  `ChainStreamInterceptor` option among its arguments, and at least one
  service is registered on it.
- **GA002** (warning; blocker with `--strict`) — an interceptor is present,
  and its same-file/package-resolvable body contains a `switch`/`if` on
  `.FullMethod` that reads as a per-method bypass.

## Explicitly out of scope for v0.1

- **Cross-package interceptor resolution.** An interceptor referenced via
  `pkg.SomeFunc` is recognized as "an interceptor option is present" (so it
  correctly suppresses GA001), but its body is never fetched or inspected
  for GA002, because doing so would require resolving Go module imports and
  reading files outside the set passed to the analyzer.
- **Cross-file/cross-package service-registration matching.** A
  `Register*Server` call in a different file from the `grpc.NewServer(...)`
  call it's logically wired to is not matched to it.
- **Full data-flow / call-graph analysis.** Variable resolution for both the
  server handle and the interceptor argument is name-based within a single
  parse unit, not a real SSA/points-to analysis. A server reassigned through
  multiple variables, or an interceptor built via a factory function call
  rather than a direct `grpc.UnaryInterceptor(...)` call, will not be
  perfectly tracked.
- **Distinguishing a legitimate documented exemption from an accidental
  one** in GA002 — it is a heuristic, syntactic tell, not a proof of an
  actual security bug. Treat GA002 as "worth a human glance," not "always
  wrong."
- **Any other auth mechanism** — mTLS-only authentication via
  `grpc.Creds(...)`, an API-gateway-enforced auth layer in front of the
  gRPC server, or auth enforced inside every individual RPC handler body
  rather than via an interceptor — is not evaluated at all. `grpcauthgap`
  only looks at the interceptor-registration shape; a server relying
  entirely on one of these other mechanisms will correctly not need an
  interceptor, but `grpcauthgap` has no way to know that and will still
  flag GA001 if no interceptor option is present. This is a real, expected
  false-positive class for such servers, not a bug.

## Architecture

- **`finding.go`** — `Finding` value type and `Severity`.
- **`parse.go`** — `CollectGoFiles` (file or recursive directory walk,
  excluding `_test.go`) and `ParseFiles` (parses each file with
  `go/parser`, resolving its local `google.golang.org/grpc` import alias).
- **`rules.go`** — the AST-walk implementation of GA001 and GA002:
  `findNewServerCalls`, `classifyServerOption`, `findRegisterCalls`,
  `checkInterceptorBypass`, `findFullMethodBypass`.
- **`report.go`** — deterministic sorting plus `RenderText`/`RenderJSON`.
- **`main.go`** — the `grpcauthgap check <path> [--json] [--strict]` CLI
  entry point and exit-code policy.

## Testing

- **Unit tests** (`rules_test.go`, `parse_test.go`, `report_test.go`) cover
  GA001 detection, the clean single- and multi-service (chained interceptor)
  cases, GA002 via both `switch` and `if` forms, the "unknown option isn't
  flagged" false-positive guard, a server with no registered service
  producing no findings even with zero interceptors, files that don't
  import `grpc` being skipped entirely, aliased-import detection, and
  JSON/text rendering plus deterministic sort order.
- **Integration tests** (`main_test.go`,
  `TestIntegration_RealBinary`) build the real `grpcauthgap` binary with
  `go build` and run it as a subprocess against the fixtures in
  `testdata/`, asserting on actual process exit codes and stdout/stderr —
  not just the in-process `run()` function — covering GA001, the clean
  cases, GA002 with and without `--strict`, `--json` output, and usage/
  missing-file errors.
- Fixtures in `testdata/`: `ga001-no-interceptor.go` (blocker),
  `clean-with-interceptor.go` (a proper `UnaryInterceptor`, clean),
  `ga002-method-bypass.go` (an interceptor with a `switch info.FullMethod`
  bypass), `clean-multi-service.go` (two services registered on one server
  using `ChainUnaryInterceptor`, clean), and
  `unknown-option-not-flagged.go` (a variable-passed opaque `ServerOption`,
  confirming no GA001 false positive).

## Package identity

- **Name:** `grpcauthgap`.
- **Ecosystem:** Go (module + CLI).
- **License:** MIT.
- **Local path:** `packages/go/grpcauthgap/`.
