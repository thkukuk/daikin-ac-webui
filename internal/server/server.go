// Package server wires up daikin-ac-webui's HTTPS listener.
package server

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"

	"github.com/thkukuk/daikin-ac-webui/internal/config"
)

// Server is daikin-ac-webui's HTTPS frontend.
type Server struct {
	httpSrv *http.Server
}

// New builds a Server listening on cfg.Listen, serving handler over TLS
// using cfg's certificate/key.
func New(cfg *config.Config, handler http.Handler) (*Server, error) {
	tlsConfig, err := buildTLSConfig(cfg)
	if err != nil {
		return nil, err
	}

	return &Server{
		httpSrv: &http.Server{
			Addr:      cfg.Listen,
			Handler:   handler,
			TLSConfig: tlsConfig,
		},
	}, nil
}

func buildTLSConfig(cfg *config.Config) (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(cfg.TLS.Cert, cfg.TLS.Key)
	if err != nil {
		return nil, fmt.Errorf("loading server certificate/key: %w", err)
	}
	return &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{cert},
	}, nil
}

// ListenAndServe starts accepting requests; it blocks until the server is
// shut down.
func (s *Server) ListenAndServe() error {
	return s.httpSrv.ListenAndServeTLS("", "")
}

// Shutdown gracefully stops accepting new requests.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.httpSrv.Shutdown(ctx)
}
