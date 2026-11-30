package provider

import (
	"os"
	"path/filepath"
	"time"

	"github.com/motim/terraform-provider-lima/internal/lima"
)

// Client wraps the lima service with provider-level configuration.
type Client struct {
	Service *lima.Service
}

// newClient builds a Client from the given configuration values. Empty strings
// fall back to the library defaults (limactl binary lookup on PATH, ~/.lima).
func newClient(limactlPath, limaHome string, timeout, startTimeout time.Duration) (*Client, error) {
	if limactlPath == "" {
		limactlPath = defaultLimactlPath
	}

	if limaHome == "" {
		home := os.Getenv("HOME")
		if home == "" {
			return nil, errMissingLimaHome
		}

		limaHome = filepath.Join(home, defaultLimaHomeDir)
	}

	svc := lima.NewDefaultService()
	svc.Controller.Path = limactlPath
	svc.Controller.Home = limaHome

	if timeout > 0 {
		svc.Timeout = timeout
	}

	if startTimeout > 0 {
		svc.StartTimeout = startTimeout
	}

	return &Client{Service: svc}, nil
}
