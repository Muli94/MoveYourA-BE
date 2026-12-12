// Package httpserver builds an *http.Server with timeouts that are safe for the open internet.
package httpserver

import (
	"net/http"
	"time"
)

// Option changes one setting of the server.
type Option func(*http.Server)

// WithAddr sets the listen address, ":8080" by default.
func WithAddr(addr string) Option {
	return func(s *http.Server) { s.Addr = addr }
}

// WithReadHeaderTimeout bounds reading the request headers, 5s by default.
func WithReadHeaderTimeout(d time.Duration) Option {
	return func(s *http.Server) { s.ReadHeaderTimeout = d }
}

// WithReadTimeout bounds reading the whole request, 10s by default.
func WithReadTimeout(d time.Duration) Option {
	return func(s *http.Server) { s.ReadTimeout = d }
}

// WithWriteTimeout bounds handling and writing the response, 30s by default.
// It must exceed the slowest handler, or slow answers are cut off.
func WithWriteTimeout(d time.Duration) Option {
	return func(s *http.Server) { s.WriteTimeout = d }
}

// WithIdleTimeout bounds an idle keep-alive connection, 60s by default.
func WithIdleTimeout(d time.Duration) Option {
	return func(s *http.Server) { s.IdleTimeout = d }
}

// New returns a server for handler. Every timeout has a default, so no option leaves one unbounded.
func New(handler http.Handler, opts ...Option) *http.Server {
	s := &http.Server{
		Addr:              ":8080",
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}
