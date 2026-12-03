package transport

import (
	"context"
	"fmt"
	"net"
	"net/http"
)

var localIP = DefaultLocalIP

func DefaultLocalIP(ctx context.Context) (string, error) {
	dialer := &net.Dialer{}
	conn, err := dialer.DialContext(ctx, "udp", "8.8.8.8:80")
	if err != nil {
		return "", fmt.Errorf("dial udp: %w", err)
	}
	defer conn.Close()

	addr, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok {
		return "", fmt.Errorf("unexpected local addr type %T", conn.LocalAddr())
	}
	return addr.IP.String(), nil
}

type RealIPTransport struct {
	Base http.RoundTripper
}

// NewRealIPTransport creates a new RealIPTransport
func NewRealIPTransport(base http.RoundTripper) *RealIPTransport {
	return &RealIPTransport{
		Base: base,
	}
}

// RoundTrip set real ip to header
// Resolve IP per request: under DHCP the host address may change at runtime.
func (t *RealIPTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	ip, err := localIP(req.Context())
	if err != nil || ip == "" {
		return t.Base.RoundTrip(req)
	}

	clone := req.Clone(req.Context())
	clone.Header.Set("X-Real-IP", ip)
	return t.Base.RoundTrip(clone)
}
