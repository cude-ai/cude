package relay

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// All download locations and digests are part of the runner build.
// Neither the hub nor the CLI accepts a package name, command, URL or path.
type release struct{ Version, URL, Digest, Prefix, Binary string }

//go:embed tool-releases.json
var releaseData []byte
var platforms = func() map[string]map[string]release {
	var m map[string]map[string]release
	if json.Unmarshal(releaseData, &m) != nil {
		panic("invalid bundled release manifest")
	}
	return m
}()
var releases = platforms[runtime.GOOS+"-"+runtime.GOARCH]
var toolList = []Runtime{
	{Key: "claude", Label: "Claude Code", Login: "claude auth login"},
	{Key: "codex", Label: "Codex", Login: "codex login --device-auth"},
	{Key: "gemini", Label: "Gemini CLI", Login: "gemini"},
	{Key: "opencode", Label: "OpenCode", Login: "opencode auth login --provider openai"},
}

func knownTool(key string) bool {
	for _, t := range toolList {
		if key == t.Key {
			return true
		}
	}
	return false
}
func parseTools(raw string) ([]string, error) {
	if raw == "" || raw == "none" {
		return nil, nil
	}
	seen := map[string]bool{}
	var keys []string
	for _, s := range strings.Split(raw, ",") {
		k := strings.TrimSpace(s)
		if !knownTool(k) {
			return nil, errors.New("choose only claude, codex, gemini or opencode with --tools")
		}
		if !seen[k] {
			keys = append(keys, k)
			seen[k] = true
		}
	}
	return keys, nil
}

var versionNumber = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

func managedTool(dir, key string) (string, string) {
	if dir == "" || !knownTool(key) || releases[key].Binary == "" {
		return "", ""
	}
	root := filepath.Join(dir, "tools", key)
	data, err := os.ReadFile(filepath.Join(root, "active"))
	if err != nil || !versionNumber.Match(data) {
		return "", ""
	}
	version := string(data)
	path := filepath.Join(root, version, releases[key].Binary)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0100 == 0 {
		return "", ""
	}
	return path, version
}
func toolPath(dir, key string) string {
	if path, _ := managedTool(dir, key); path != "" {
		return path
	}
	return lookup(key)
}
func runtimes(homes ...string) []Runtime {
	dir := ""
	if len(homes) > 0 {
		dir = homes[0]
	}
	result := append([]Runtime(nil), toolList...)
	for i := range result {
		t := &result[i]
		_, t.ManagedVersion = managedTool(dir, t.Key)
		t.Installed = t.ManagedVersion != "" || lookup(t.Key) != ""
		t.Release = releases[t.Key].Version
	}
	return result
}

var badArchive = errors.New("Package verification failed. No changes were made.")
var downloadFailed = errors.New("Could not download the pinned CLI package. Check outbound HTTPS access and retry.")
var storageFailed = errors.New("Could not prepare the private tools directory. Check available disk space and permissions.")

func fetchRelease(ctx context.Context, rel release, dest string) error {
	client := http.Client{Timeout: 12 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, "GET", rel.URL, nil)
	if err != nil || req.URL.Scheme != "https" || (req.URL.Host != "registry.npmjs.org" && req.URL.Host != "nodejs.org") {
		return badArchive
	}
	res, err := client.Do(req)
	if err != nil {
		return downloadFailed
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return downloadFailed
	}
	return unpack(ctx, rel, res.Body, dest)
}
func unpack(ctx context.Context, rel release, src io.Reader, dest string) error {
	f, err := os.CreateTemp(dest, ".package-")
	if err != nil {
		return storageFailed
	}
	defer os.Remove(f.Name())
	defer f.Close()
	var h hash.Hash = sha512.New()
	if len(rel.Digest) == 64 {
		h = sha256.New()
	}
	const max = 256 << 20
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(src, max+1))
	if err != nil {
		return downloadFailed
	}
	if n > max || hex.EncodeToString(h.Sum(nil)) != rel.Digest {
		return badArchive
	}
	if _, err = f.Seek(0, 0); err != nil {
		return storageFailed
	}
	zipped, err := gzip.NewReader(f)
	if err != nil {
		return badArchive
	}
	defer zipped.Close()
	tarball := tar.NewReader(io.LimitReader(zipped, 768<<20))
	found := false
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		entry, err := tarball.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return badArchive
		}
		if !strings.HasPrefix(entry.Name, rel.Prefix) || entry.Typeflag == tar.TypeDir {
			continue
		}
		name := strings.TrimPrefix(entry.Name, rel.Prefix)
		if !filepath.IsLocal(name) || filepath.Clean(name) != name {
			return badArchive
		}
		// Only the Node runtime is required by the bundled Gemini CLI.
		if rel.Binary == "bin/node" && name != "bin/node" && name != "LICENSE" {
			continue
		}
		if entry.Typeflag != tar.TypeReg {
			return badArchive
		}
		target := filepath.Join(dest, name)
		if os.MkdirAll(filepath.Dir(target), 0700) != nil {
			return storageFailed
		}
		mode := os.FileMode(0600)
		if entry.Mode&0111 != 0 || name == rel.Binary {
			mode = 0700
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			return storageFailed
		}
		_, err = io.Copy(out, tarball)
		if out.Close() != nil || err != nil {
			return storageFailed
		}
		if name == rel.Binary && entry.Size > 0 {
			found = true
		}
	}
	if !found {
		return badArchive
	}
	return nil
}

type installer func(context.Context, release, string) error

func installTool(ctx context.Context, dir, key string, update bool, fetch installer) error {
	rel := releases[key]
	if !knownTool(key) || rel.Version == "" {
		return errors.New("No pinned release for this platform.")
	}
	_, version := managedTool(dir, key)
	if update && version == "" {
		return errors.New("Only a cude-managed tool can be updated.")
	}
	if !update && (lookup(key) != "" || version != "") || version == rel.Version {
		return nil
	}
	root := filepath.Join(dir, "tools", key)
	for _, p := range []string{filepath.Dir(root), root} {
		if err := os.Mkdir(p, 0700); err != nil && !os.IsExist(err) {
			return storageFailed
		}
		if info, err := os.Lstat(p); err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
			return storageFailed
		}
	}
	tmp, err := os.MkdirTemp(root, ".staging-")
	if err != nil {
		return storageFailed
	}
	defer os.RemoveAll(tmp)
	if err = fetch(ctx, rel, tmp); err != nil {
		return err
	}
	if key == "gemini" {
		sub := filepath.Join(tmp, "node-runtime")
		if os.Mkdir(sub, 0700) != nil {
			return storageFailed
		}
		if err = fetch(ctx, releases["node"], sub); err != nil {
			return err
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	dest := filepath.Join(root, rel.Version)
	if err = os.Rename(tmp, dest); err != nil {
		return storageFailed
	}
	if writePrivate(filepath.Join(root, "active"), []byte(rel.Version)) != nil {
		os.RemoveAll(dest)
		return storageFailed
	}
	if version != "" {
		os.RemoveAll(filepath.Join(root, version))
	}
	return nil
}
func removeTool(dir, key string) error {
	_, version := managedTool(dir, key)
	if version == "" {
		return errors.New("This CLI is not managed by cude.")
	}
	root := filepath.Join(dir, "tools", key)
	if os.Remove(filepath.Join(root, "active")) != nil || os.RemoveAll(filepath.Join(root, version)) != nil {
		return storageFailed
	}
	return nil
}

func cliAction(op string) bool {
	return op == "installCLI" || op == "updateCLI" || op == "removeCLI" || op == "connectCLI"
}
func (r *runner) manageCLI(ctx context.Context, a Action) error {
	if !validCLIAction(a) {
		return errors.New("Invalid CLI request.")
	}
	key := a.Choice
	s := &r.state
	if s.ToolErrors == nil {
		s.ToolErrors = map[string]string{}
	}
	delete(s.ToolErrors, key)
	if a.Op == "connectCLI" {
		return r.connectCLI(ctx, a)
	}
	verb := map[string]string{"installCLI": "Installing", "updateCLI": "Updating", "removeCLI": "Removing"}[a.Op]
	r.stage(verb + " " + key)
	var err error
	if a.Op == "removeCLI" {
		err = removeTool(r.o.Dir, key)
	} else {
		if a.Op == "installCLI" && toolPath(r.o.Dir, key) != "" {
			return nil
		}
		err = installTool(ctx, r.o.Dir, key, a.Op == "updateCLI", fetchRelease)
	}
	if err != nil {
		if ctx.Err() == nil {
			s.ToolErrors[key] = err.Error()
		}
		return fmt.Errorf("%s: %w", key, err)
	}
	for _, m := range s.Models {
		if m.Engine == key {
			delete(s.Checked, m.ID)
		}
	}
	s.auth(key, "unknown")
	s.Engines = runtimes(r.o.Dir)
	r.message(verb + " " + key + " completed")
	return r.probeOneWithoutRequest(ctx, key)
}
