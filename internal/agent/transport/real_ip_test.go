package transport

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestRealIPTransport(t *testing.T) {
	tests := []struct {
		name        string
		localIP     func(context.Context) (string, error)
		wantHeader  string
		wantMutated bool
	}{
		{
			name:        "valid ipv4",
			localIP:     func(context.Context) (string, error) { return "10.0.0.1", nil },
			wantHeader:  "10.0.0.1",
			wantMutated: false,
		},
		{
			name:        "valid ipv6",
			localIP:     func(context.Context) (string, error) { return "2001:db8::1", nil },
			wantHeader:  "2001:db8::1",
			wantMutated: false,
		},
		{
			name:        "localIP returns error — header not set",
			localIP:     func(context.Context) (string, error) { return "", errors.New("dial failed") },
			wantHeader:  "",
			wantMutated: false,
		},
		{
			name:        "localIP returns empty — header not set",
			localIP:     func(context.Context) (string, error) { return "", nil },
			wantHeader:  "",
			wantMutated: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			old := localIP
			localIP = tt.localIP
			t.Cleanup(func() { localIP = old })

			var got *http.Request
			tr := &RealIPTransport{
				Base: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					got = r
					return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
				}),
			}

			req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", nil)
			origHeader := req.Header

			resp, err := tr.RoundTrip(req)
			require.NoError(t, err)

			if resp != nil && resp.Body != nil {
				defer resp.Body.Close()
			}

			require.NotNil(t, got)

			assert.Equal(t, tt.wantHeader, got.Header.Get("X-Real-IP"))

			if tt.wantMutated {
				assert.Equal(t, tt.wantHeader, origHeader.Get("X-Real-IP"))
			} else {
				assert.Empty(t, origHeader.Get("X-Real-IP"),
					"original request header must not be mutated")
			}
		})
	}
}
