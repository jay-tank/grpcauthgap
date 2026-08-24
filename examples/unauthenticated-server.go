//go:build ignore

// This file is a standalone fixture for grpcauthgap itself, not a buildable
// part of this Go module — it references placeholder packages
// (example.com/greet/gen) that don't exist. See examples/README.md.
package example

import (
	"net"

	pb "example.com/greet/gen"
	"google.golang.org/grpc"
)

type greetServer struct {
	pb.UnimplementedGreeterServer
}

func startServer(lis net.Listener) error {
	s := grpc.NewServer()
	pb.RegisterGreeterServer(s, &greetServer{})
	return s.Serve(lis)
}
