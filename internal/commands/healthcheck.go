package commands

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/syntaqx/serve/internal/config"
)

// healthcheckTimeout bounds a single probe so a hung server reports unhealthy
// rather than blocking the container runtime.
const healthcheckTimeout = 3 * time.Second

// Healthcheck implements the command `healthcheck`, which probes the running
// server's health endpoint and returns an error unless it answers 200 OK. It
// exists so container images without a shell or wget (such as scratch) can
// still declare a Docker HEALTHCHECK.
//
// A container's HEALTHCHECK runs as a separate process that only sees the
// image's environment, not flags given to the server (e.g. `serve -ssl`). So if
// the configured scheme fails, the other one is tried before giving up.
func Healthcheck(ctx context.Context, cfg *config.Config) error {
	url, err := healthcheckURL(cfg)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, healthcheckTimeout)
	defer cancel()

	client := &http.Client{
		Transport: &http.Transport{
			// The probe only ever targets this container's own listener, which
			// commonly uses a self-signed or hostname-mismatched certificate.
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // loopback self-probe
		},
	}

	err = probe(ctx, client, url)
	if err == nil {
		return nil
	}

	alt := *cfg
	alt.EnableSSL = !cfg.EnableSSL
	altURL, _ := healthcheckURL(&alt)
	if probe(ctx, client, altURL) == nil {
		return nil
	}
	return err
}

func probe(ctx context.Context, client *http.Client, url string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}

	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("healthcheck: %w", err)
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck: %s returned %s", url, res.Status)
	}
	return nil
}

// healthcheckURL builds the URL of the local health endpoint from the same
// configuration the server uses, so flags and SERVE_* variables apply to both.
func healthcheckURL(cfg *config.Config) (string, error) {
	if cfg.HealthPath == "" {
		return "", errors.New("healthcheck: health endpoint is disabled (empty --health-path)")
	}

	host := cfg.Host
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}

	scheme := "http"
	if cfg.EnableSSL {
		scheme = "https"
	}

	return fmt.Sprintf("%s://%s%s", scheme, net.JoinHostPort(host, cfg.Port), cfg.HealthPath), nil
}
