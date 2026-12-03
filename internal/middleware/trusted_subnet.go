package middleware

import (
	"net"
	"net/http"
)

// TrustedSubnet restricts access by IP
func TrustedSubnet(subnet *net.IPNet) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			peerHost, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
				return
			}
			peerIP := net.ParseIP(peerHost)

			if peerIP == nil {
				http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
				return
			}

			var clientIP net.IP
			if subnet.Contains(peerIP) {
				// trust proxy
				raw := r.Header.Get("X-Real-IP")
				clientIP = net.ParseIP(raw)
				if clientIP == nil {
					http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
					return
				}
			} else {
				//direct connect
				clientIP = peerIP
			}

			if !subnet.Contains(clientIP) {
				http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
