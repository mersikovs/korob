package grpcserver

import (
	"context"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

// NewIPInterceptor restricts access by IP
func NewIPInterceptor(subnet *net.IPNet) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		p, ok := peer.FromContext(ctx)
		if !ok || p.Addr == nil {
			return nil, status.Error(codes.PermissionDenied, "no peer info")
		}
		peerHost, _, err := net.SplitHostPort(p.Addr.String())
		if err != nil {
			return nil, status.Error(codes.PermissionDenied, "malformed peer addr")
		}
		peerIP := net.ParseIP(peerHost)
		if peerIP == nil {
			return nil, status.Error(codes.PermissionDenied, "invalid peer ip")
		}

		var clientIP net.IP
		if subnet.Contains(peerIP) {
			// trusted proxy: honor x-real-ip, fail-closed if missing
			md, ok := metadata.FromIncomingContext(ctx)
			if !ok {
				return nil, status.Error(codes.PermissionDenied, "missing metadata")
			}
			ips := md.Get("x-real-ip")
			if len(ips) == 0 {
				return nil, status.Error(codes.PermissionDenied, "missing x-real-ip")
			}
			clientIP = net.ParseIP(ips[0])
			if clientIP == nil {
				return nil, status.Error(codes.PermissionDenied, "invalid x-real-ip")
			}
		} else {
			// direct connection: peer is the client
			clientIP = peerIP
		}

		if !subnet.Contains(clientIP) {
			return nil, status.Errorf(codes.PermissionDenied, "ip %s is not in trusted subnet", clientIP)
		}
		return handler(ctx, req)
	}
}
