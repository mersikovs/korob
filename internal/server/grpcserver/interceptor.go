package grpcserver

import (
	"context"
	"fmt"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// NewIPInterceptor ip control
func NewIPInterceptor(subnet *net.IPNet) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
		md, ok := metadata.FromIncomingContext(ctx)
		if !ok {
			return nil, status.Error(codes.PermissionDenied, "missing metadata")
		}

		ips := md.Get("x-real-ip")
		if len(ips) == 0 {
			return nil, status.Error(codes.PermissionDenied, "missing x-real-ip header")
		}

		ip := net.ParseIP(ips[0])
		if ip == nil {
			return nil, status.Error(codes.PermissionDenied, "invalid x-real-ip format")
		}

		if !subnet.Contains(ip) {
			fmt.Println("not in trusted subnet")
			return nil, status.Errorf(codes.PermissionDenied, "ip %s is not in trusted subnet", ip.String())
		}

		return handler(ctx, req)
	}
}
