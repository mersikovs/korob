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
		realIP     string
		wantStatus int
	}{
		{"ip in subnet", subnet, "10.1.2.3", http.StatusOK},
		{"ip not in subnet", subnet, "203.0.113.5", http.StatusForbidden},
		{"ipv6 in subnet", ipv6Subnet, "2001:db8::1", http.StatusOK},
		{"ipv6 not in subnet", ipv6Subnet, "2001:db9::1", http.StatusForbidden},
		{"missing X-Real-IP", subnet, "", http.StatusForbidden},
		{"malformed X-Real-IP", subnet, "not-an-ip", http.StatusForbidden},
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
			if tt.realIP != "" {
				req.Header.Set("X-Real-IP", tt.realIP)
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
