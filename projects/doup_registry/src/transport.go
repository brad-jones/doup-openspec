package src

import (
	"fmt"
	"net"
	"net/http"
)

// PlainHTTPRefusedError is a plain HTTP request to anything but a loopback registry, which is never sent.
type PlainHTTPRefusedError struct {
	Host string
}

func (e *PlainHTTPRefusedError) Error() string {
	return fmt.Sprintf("refusing plain HTTP to %s: plain HTTP is only allowed to loopback registries", e.Host)
}

// loopbackOnlyHTTP refuses every `http://` request whose host isn't `localhost` or a loopback IP, as docker's default
// insecure registries allow, & sends everything else through next. go-containerregistry would also speak plain HTTP to
// private network addresses, which the runtime wouldn't pull from & which could carry credentials unencrypted.
type loopbackOnlyHTTP struct {
	next http.RoundTripper
}

func (t loopbackOnlyHTTP) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL.Scheme == "http" && !isLoopback(request.URL.Hostname()) {
		if request.Body != nil {
			_ = request.Body.Close()
		}
		return nil, &PlainHTTPRefusedError{Host: request.URL.Host}
	}
	return t.next.RoundTrip(request)
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
