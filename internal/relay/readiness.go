package relay

import (
	"context"
	"net/http"
	"path/filepath"
	"time"
)

// Probes never take the scheduler lock, advance leases or contact providers.
type serviceHealth struct {
	Database           string
	DatabaseMS         int64
	Registry, Identity bool
}

func (s serviceHealth) ready() bool {
	return s.Registry && s.Identity && (s.Database == "ready" || s.Database == "local")
}

func (a *accessStore) identityHealthy() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.unchanged() {
		return false
	}
	// Check the key against the live cipher even before the first access event.
	disk, err := privateCipher(filepath.Join(a.dir, "identity.key"), false)
	if err != nil {
		return false
	}
	aad := []byte("cude readiness v1")
	proof := a.aead.Seal(nil, nil, nil, aad)
	_, err = disk.Open(nil, nil, proof, aad)
	return err == nil
}

func (h *hub) checkServices(parent context.Context) serviceHealth {
	out := serviceHealth{
		Database: "local",
		Registry: privateDirectory(h.dir) && privateDirectory(filepath.Join(h.dir, "registry")),
		Identity: h.access != nil && h.access.identityHealthy(),
	}
	if s := h.records; s != nil {
		start := time.Now()
		ctx, cancel := context.WithTimeout(parent, time.Second)
		defer cancel()
		out.Database = "unavailable"
		var ok bool
		err := s.db.QueryRowContext(ctx, `SELECT EXISTS(
			SELECT 1 FROM cude_organizations o JOIN cude_installation i ON i.organization=o.installation
			WHERE o.organization=$1 AND i.format=2)`, s.org).Scan(&ok)
		if err == nil && ok {
			out.Database = "ready"
		}
		out.DatabaseMS = time.Since(start).Milliseconds()
	}
	return out
}

func (h *hub) healthHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	// Preserve the existing Compose database ping on /healthz.
	if r.URL.Path == "/healthz" && !h.storageHealthy(r.Context()) || r.URL.Path == "/readyz" && !h.checkServices(r.Context()).ready() {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	if r.Method == "GET" {
		w.Write([]byte("ok\n"))
	}
}
