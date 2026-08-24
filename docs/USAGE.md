# Usage

```sh
grpcauthgap check <file-or-dir> [--json] [--strict]
```

## Checking a single file

```sh
grpcauthgap check server.go
```

## Checking a whole package/module tree

```sh
grpcauthgap check ./cmd/myserver
```

`grpcauthgap` walks the directory recursively, analyzing every `.go` file
(excluding `_test.go` files). Files that don't import
`google.golang.org/grpc` are skipped without error.

## JSON output for CI

```sh
grpcauthgap check ./cmd/myserver --json
```

```json
[
  {
    "code": "GA001",
    "severity": "blocker",
    "message": "grpc.NewServer has no UnaryInterceptor/StreamInterceptor/ChainUnaryInterceptor/ChainStreamInterceptor option, and service \"RegisterGreeterServer\" is registered with zero authentication",
    "file": "cmd/myserver/main.go",
    "line": 15,
    "object": "grpc.NewServer at cmd/myserver/main.go:15"
  }
]
```

## Failing CI on GA002 too

By default, a `GA002` (method-name bypass) finding is a warning: it's
printed, but the exit code stays `0`. Pass `--strict` to also fail on it:

```sh
grpcauthgap check ./cmd/myserver --strict
```

## Exit codes

| Code | Meaning |
| ---- | ------- |
| `0`  | No findings, or only `GA002` warnings without `--strict`. |
| `1`  | At least one `GA001` blocker (or a `GA002` warning with `--strict`). |
| `2`  | Usage error: bad path, no `.go` files found, or a parse error. |

## Example CI step

```yaml
- name: Check for gRPC servers missing auth interceptors
  run: |
    go install github.com/jay-tank/grpcauthgap@latest
    grpcauthgap check .
```

`grpcauthgap` doesn't use Go build-package resolution — it walks the
filesystem directly, so pass a real directory path (e.g. `.` or `./cmd`),
not a Go package pattern like `./...`.

## What's flagged and what isn't

See [`../DETAILS.md`](../DETAILS.md) for the full detection design and
named limitations (same-file/package-only interceptor body resolution,
opaque-variable server options never triggering a false-positive GA001,
and why cross-package call-graph analysis is out of scope for v0.1).
