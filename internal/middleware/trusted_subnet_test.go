package middleware

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTrustedSubnet(t *testing.T) {
	_, subnet, err := net.ParseCIDR("10.0.0.0/8")
	require.NoError(t, err)

	_, ipv6Subnet, err := net.ParseCIDR("2001:db8::/32")
	require.NoError(t, err)

	tests := []struct {
		name       string
		subnet     *net.IPNet
		remoteAddr string
		headerIP   string
		wantStatus int
	}{
		{
			name:       "direct: peer in subnet is treated as proxy, no header -> forbidden",
			subnet:     subnet,
			remoteAddr: "10.1.2.3:54321",
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "direct: peer not in subnet",
			subnet:     subnet,
			remoteAddr: "203.0.113.5:54321",
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "direct: spoofed X-Real-IP from non-proxy is ignored",
			subnet:     subnet,
			remoteAddr: "203.0.113.5:54321",
			headerIP:   "10.1.2.3",
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "direct: peer not in subnet, header also not in subnet",
			subnet:     subnet,
			remoteAddr: "203.0.113.5:54321",
			headerIP:   "203.0.113.6",
			wantStatus: http.StatusForbidden,
		},

		{
			name:       "proxy: client in subnet",
			subnet:     subnet,
			remoteAddr: "10.0.0.1:54321",
			headerIP:   "10.5.6.7",
			wantStatus: http.StatusOK,
		},
		{
			name:       "proxy: client not in subnet",
			subnet:     subnet,
			remoteAddr: "10.0.0.1:54321",
			headerIP:   "203.0.113.5",
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "proxy: missing X-Real-IP (fail-closed)",
			subnet:     subnet,
			remoteAddr: "10.0.0.1:54321",
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "proxy: malformed X-Real-IP",
			subnet:     subnet,
			remoteAddr: "10.0.0.1:54321",
			headerIP:   "not-an-ip",
			wantStatus: http.StatusForbidden,
		},

		{
			name:       "ipv6 proxy: client in subnet",
			subnet:     ipv6Subnet,
			remoteAddr: "[2001:db8::ffff]:54321",
			headerIP:   "2001:db8::1",
			wantStatus: http.StatusOK,
		},
		{
			name:       "ipv6 direct: peer not in subnet, spoofed header ignored",
			subnet:     ipv6Subnet,
			remoteAddr: "[2001:db9::1]:54321",
			headerIP:   "2001:db8::1",
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "ipv6 proxy: missing header",
			subnet:     ipv6Subnet,
			remoteAddr: "[2001:db8::ffff]:54321",
			wantStatus: http.StatusForbidden,
		},

		{
			name:       "malformed RemoteAddr",
			subnet:     subnet,
			remoteAddr: "not-a-host-port",
			wantStatus: http.StatusForbidden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				w.WriteHeader(http.StatusOK)
			})

			handler := TrustedSubnet(tt.subnet)(next)
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			req.RemoteAddr = tt.remoteAddr
			if tt.headerIP != "" {
				req.Header.Set("X-Real-IP", tt.headerIP)
			}
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			assert.Equal(t, tt.wantStatus, rec.Code)
			if tt.wantStatus == http.StatusOK {
				assert.True(t, called, "next must be called for allowed request")
			} else {
				assert.False(t, called, "next must not be called for forbidden request")
			}
		})
	}
}
