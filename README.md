# grpcauthgap

A static analyzer for Go gRPC servers (`google.golang.org/grpc`) that flags:

- a `grpc.NewServer(...)` call with **no auth interceptor at all** — every
  RPC method on every service registered on it is reachable with zero
  authentication (`GA001`, blocker), and
- an interceptor that **is** present but contains a visible per-method
  bypass check (`switch info.FullMethod` / `if info.FullMethod == ...`) that
  skips the auth check for specific RPCs (`GA002`, warning — worth a human
  review, not necessarily a bug).

gRPC applies authentication at the *server* level, not per-route like most
HTTP frameworks. Adding a new RPC method to a `.proto`-generated service
never requires touching the interceptor wiring, so it's easy for a server to
end up with **no interceptor configured at all** and nobody notices, because
every method still "works" — it just also works for anyone. See
[`DETAILS.md`](DETAILS.md) for the full gap analysis and scope.

## Install

```sh
go install github.com/jay-tank/grpcauthgap@latest
```

Or build from source:

```sh
CGO_ENABLED=0 go build -o grpcauthgap .
```

## Usage

```sh
grpcauthgap check <file-or-dir> [--json] [--strict]
```

- `check <file-or-dir>` — analyze a single `.go` file, or every `.go` file
  (recursively, excluding `_test.go`) under a directory.
- `--json` — emit findings as a JSON array instead of human-readable text.
- `--strict` — also exit non-zero when only `GA002` (warning) findings are
  present.

Exit codes: `0` clean (or warnings only, without `--strict`), `1` a `GA001`
blocker was found (or a `GA002` warning with `--strict`), `2` usage error
(bad path, no Go files, parse error).

See [`docs/USAGE.md`](docs/USAGE.md) for full examples and
[`examples/`](examples/) for a runnable fixture.

## Scope (v0.1)

Real `go/ast`/`go/parser` analysis, not a regex scan — see
[`DETAILS.md`](DETAILS.md) for exactly what is and isn't resolvable in v0.1
(same-file/package interceptor resolution, the treatment of interceptor
options passed in as opaque variables, and why cross-package call-graph
analysis is out of scope).

## License

MIT — see [`LICENSE`](LICENSE).
