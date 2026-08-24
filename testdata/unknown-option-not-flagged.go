package example

import (
	"net"

	pb "example.com/greet/gen"
	"example.com/greet/serveropts"
	"google.golang.org/grpc"
)

type greetServer struct {
	pb.UnimplementedGreeterServer
}

func startServer(lis net.Listener) error {
	// opt is a pre-built grpc.ServerOption from another package. v0.1 can't
	// verify what it does, so it must not be flagged as "no interceptor".
	opt := serveropts.AuthOption()
	s := grpc.NewServer(opt)
	pb.RegisterGreeterServer(s, &greetServer{})
	return s.Serve(lis)
}
