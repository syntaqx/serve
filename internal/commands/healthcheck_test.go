package commands

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/syntaqx/serve/internal/config"
	"github.com/syntaqx/serve/internal/middleware"
)

func configFor(t *testing.T, srv *httptest.Server, ssl bool) *config.Config {
	t.Helper()
	u, err := url.Parse(srv.URL)
	require.NoError(t, err)
	host, port, err := net.SplitHostPort(u.Host)
	require.NoError(t, err)
	return &config.Config{Host: host, Port: port, EnableSSL: ssl, HealthPath: "/healthz"}
}

func TestHealthcheckHealthy(t *testing.T) {
	srv := httptest.NewServer(middleware.Health("/healthz")(http.NotFoundHandler()))
	defer srv.Close()

	assert.NoError(t, Healthcheck(context.Background(), configFor(t, srv, false)))
}

func TestHealthcheckTLS(t *testing.T) {
	srv := httptest.NewTLSServer(middleware.Health("/healthz")(http.NotFoundHandler()))
	defer srv.Close()

	assert.NoError(t, Healthcheck(context.Background(), configFor(t, srv, true)))
}

func TestHealthcheckSchemeFallback(t *testing.T) {
	// Server enabled TLS by flag, but the probe only sees the default (http).
	tlsSrv := httptest.NewTLSServer(middleware.Health("/healthz")(http.NotFoundHandler()))
	defer tlsSrv.Close()
	assert.NoError(t, Healthcheck(context.Background(), configFor(t, tlsSrv, false)))

	// And the reverse: SERVE_SSL set for the probe, server is plain http.
	srv := httptest.NewServer(middleware.Health("/healthz")(http.NotFoundHandler()))
	defer srv.Close()
	assert.NoError(t, Healthcheck(context.Background(), configFor(t, srv, true)))
}

func TestHealthcheckUnhealthyStatus(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()

	assert.Error(t, Healthcheck(context.Background(), configFor(t, srv, false)))
}

func TestHealthcheckNoServer(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	cfg := configFor(t, srv, false)
	srv.Close()

	assert.Error(t, Healthcheck(context.Background(), cfg))
}

func TestHealthcheckDisabled(t *testing.T) {
	err := Healthcheck(context.Background(), &config.Config{Port: "8080"})
	assert.ErrorContains(t, err, "disabled")
}

func TestHealthcheckURL(t *testing.T) {
	tests := []struct {
		name string
		cfg  config.Config
		want string
	}{
		{"wildcard host", config.Config{Host: "0.0.0.0", Port: "8080", HealthPath: "/healthz"}, "http://127.0.0.1:8080/healthz"},
		{"ipv6 wildcard", config.Config{Host: "::", Port: "8080", HealthPath: "/healthz"}, "http://127.0.0.1:8080/healthz"},
		{"empty host", config.Config{Port: "9000", HealthPath: "/up"}, "http://127.0.0.1:9000/up"},
		{"specific host", config.Config{Host: "10.0.0.5", Port: "8080", HealthPath: "/healthz"}, "http://10.0.0.5:8080/healthz"},
		{"ssl", config.Config{Host: "0.0.0.0", Port: "8443", EnableSSL: true, HealthPath: "/healthz"}, "https://127.0.0.1:8443/healthz"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := healthcheckURL(&tt.cfg)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
