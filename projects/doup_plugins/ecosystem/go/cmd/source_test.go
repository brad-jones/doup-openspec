package main

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTransportSendsUserAgent(t *testing.T) {
	var got string
	tr := &limitedTransport{
		base: transport(func(r *http.Request) (*http.Response, error) {
			got = r.Header.Get("User-Agent")
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
		}),
		slots:     make(chan struct{}, 1),
		userAgent: "doup-ecosystem-go/1.2.3",
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://proxy.golang.org/", nil)
	require.NoError(t, err)
	resp, err := tr.RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, "doup-ecosystem-go/1.2.3", got)
}

func TestTransportPreservesCacheControl(t *testing.T) {
	for _, value := range []string{"", "max-age=42"} {
		t.Run(value, func(t *testing.T) {
			tr := &limitedTransport{
				base: transport(func(r *http.Request) (*http.Response, error) {
					require.Equal(t, value, r.Header.Get("Cache-Control"))
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
				}),
				slots: make(chan struct{}, 1),
			}
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://proxy.golang.org/", nil)
			require.NoError(t, err)
			if value != "" {
				req.Header.Set("Cache-Control", value)
			}
			resp, err := tr.RoundTrip(req)
			require.NoError(t, err)
			require.NoError(t, resp.Body.Close())
		})
	}
}
