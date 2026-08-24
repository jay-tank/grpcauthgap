# Example

```sh
go run . check examples/unauthenticated-server.go
```

Expected output:

```
Found 1 gRPC auth-interceptor gap(s):

  [GA001] (blocker) examples/unauthenticated-server.go:20: grpc.NewServer has no UnaryInterceptor/StreamInterceptor/ChainUnaryInterceptor/ChainStreamInterceptor option, and service "RegisterGreeterServer" is registered with zero authentication
```

`grpc.NewServer()` is called with no options at all, and `GreeterServer` is
registered on it — every RPC method on `GreeterServer` is reachable with no
authentication check whatsoever.

Compare against `testdata/clean-with-interceptor.go` in the package root,
which adds `grpc.UnaryInterceptor(authInterceptor)` and produces no findings,
and `testdata/ga002-method-bypass.go`, which has an interceptor but contains
a visible `switch info.FullMethod` bypass worth a human review (GA002,
warning-only unless `--strict` is passed).
