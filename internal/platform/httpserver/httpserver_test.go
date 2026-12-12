package httpserver

import (
	"net/http"
	"testing"
	"time"
)

func TestNew(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		opts  []Option
		check func(*http.Server) bool
	}{
		{"defaults bound every timeout", nil, func(s *http.Server) bool {
			return s.Addr == ":8080" && s.ReadHeaderTimeout > 0 && s.ReadTimeout > 0 && s.WriteTimeout > 0 && s.IdleTimeout > 0
		}},
		{"options override", []Option{WithAddr(":9000"), WithWriteTimeout(time.Minute)}, func(s *http.Server) bool {
			return s.Addr == ":9000" && s.WriteTimeout == time.Minute && s.ReadTimeout == 10*time.Second
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if s := New(http.NotFoundHandler(), tt.opts...); !tt.check(s) {
				t.Fatalf("unexpected server %+v", s)
			}
		})
	}
}
