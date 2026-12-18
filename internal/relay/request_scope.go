package relay

import (
	"errors"
	"io"
	"net/http"
	"os"
)

// An explicit browser scope must match the resolved workspace. Machine
// clients keep using their own bearer and organization-specific base URL.
func (h *hub) requestScope(r *http.Request) bool {
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		return false
	}
	for _, name := range []string{"Authorization", "Origin", "X-Cude-Request", "X-Cude-User", "X-Cude-Organization"} {
		if len(r.Header.Values(name)) > 1 {
			return false
		}
	}
	if r.Header.Values("X-Cude-Organization") != nil {
		id := h.orgID
		if id == "" {
			id = defaultOrganization
		}
		if r.Header.Get("X-Cude-Organization") != id {
			return false
		}
	}
	return true
}

func singleCookie(r *http.Request, name string) (*http.Cookie, error) {
	values := r.CookiesNamed(name)
	if len(values) != 1 || values[0].Value == "" {
		return nil, http.ErrNoCookie
	}
	return values[0], nil
}

// Check the file at both ends of open. Do not follow a link to a different
// workspace's private key or read a file with group or public permissions.
func readProtected(path string) ([]byte, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	invalid := errors.New("invalid private file")
	if !before.Mode().IsRegular() || before.Mode().Perm()&0077 != 0 {
		return nil, invalid
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, invalid
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(before, opened) || opened.Mode().Perm()&0077 != 0 {
		return nil, invalid
	}
	return io.ReadAll(f)
}
