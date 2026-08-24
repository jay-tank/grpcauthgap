package example

import (
	"context"
	"net"

	greetpb "example.com/greet/gen"
	orderpb "example.com/order/gen"
	"google.golang.org/grpc"
)

type greetServer struct {
	greetpb.UnimplementedGreeterServer
}

type orderServer struct {
	orderpb.UnimplementedOrderServiceServer
}

func chainedAuth(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	return handler(ctx, req)
}

func startServer(lis net.Listener) error {
	s := grpc.NewServer(grpc.ChainUnaryInterceptor(chainedAuth))
	greetpb.RegisterGreeterServer(s, &greetServer{})
	orderpb.RegisterOrderServiceServer(s, &orderServer{})
	return s.Serve(lis)
}
