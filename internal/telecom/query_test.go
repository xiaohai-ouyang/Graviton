package telecom

import (
	"io"
	"net/http"
	"strings"
)

type testRoundTrip func(*http.Request) (*http.Response, error)

func (fn testRoundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func mockClient(fn func(*http.Request) string) *http.Client {
	client := newCarrierClient()
	client.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(fn(req)))}, nil
	})
	return client
}
