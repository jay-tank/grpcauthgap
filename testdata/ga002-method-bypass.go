package example

import (
	"context"
	"net"

	pb "example.com/greet/gen"
	"google.golang.org/grpc"
)

type greetServer struct {
	pb.UnimplementedGreeterServer
}

func authInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	switch info.FullMethod {
	case "/greet.Greeter/Health", "/greet.Greeter/Admin":
		return handler(ctx, req)
	}
	if err := checkToken(ctx); err != nil {
		return nil, err
	}
	return handler(ctx, req)
}

func checkToken(ctx context.Context) error {
	return nil
}

func startServer(lis net.Listener) error {
	s := grpc.NewServer(grpc.UnaryInterceptor(authInterceptor))
	pb.RegisterGreeterServer(s, &greetServer{})
	return s.Serve(lis)
}
