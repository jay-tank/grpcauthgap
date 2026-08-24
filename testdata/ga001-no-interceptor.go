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
