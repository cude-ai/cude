package relay

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReleaseCatalogAndSelection(t *testing.T) {
	for _, p := range []string{"darwin-amd64", "darwin-arm64", "linux-arm64", "linux-amd64"} {
		for _, key := range []string{"claude", "codex", "opencode", "gemini", "node"} {
			rel := platforms[p][key]
			if !versionNumber.MatchString(rel.Version) || !strings.HasPrefix(rel.URL, "https://") || !filepath.IsLocal(rel.Binary) || len(rel.Digest) < 64 {
				t.Fatal(p, key)
			}
		}
	}
	for _, raw := range []string{"codex,custom", "../../tool", "codex,", "all", "node", "--version"} {
		if _, err := parseTools(raw); err == nil {
			t.Fatal(raw)
		}
	}
	selected, err := parseTools("codex,opencode,codex")
	if err != nil || strings.Join(selected, ",") != "codex,opencode" {
		t.Fatal(selected)
	}
	for _, raw := range []string{"", "none"} {
		if keys, err := parseTools(raw); err != nil || len(keys) > 0 {
			t.Fatal(raw)
		}
	}
}
func sampleArchive(t *testing.T, name string) (release, []byte) {
	var b bytes.Buffer
	gzipWriter := gzip.NewWriter(&b)
	w := tar.NewWriter(gzipWriter)
	script := "#!/bin/sh\nexit 0\n"
	if err := w.WriteHeader(&tar.Header{Name: "package/" + name, Mode: 0700, Size: int64(len(script))}); err != nil {
		t.Fatal(err)
	}
	w.Write([]byte(script))
	w.Close()
	gzipWriter.Close()
	hash := sha512.Sum512(b.Bytes())
	return release{Binary: "bin/opencode", Prefix: "package/", Digest: hex.EncodeToString(hash[:])}, b.Bytes()
}
func TestValidateBeforeInstall(t *testing.T) {
	for _, name := range []string{"bin/opencode", "../../escape", "bin/other"} {
		rel, raw := sampleArchive(t, name)
		if (unpack(context.Background(), rel, bytes.NewReader(raw), t.TempDir()) == nil) != (name == "bin/opencode") {
			t.Fatal(name)
		}
		raw[10] ^= 1
		if !errors.Is(unpack(context.Background(), rel, bytes.NewReader(raw), t.TempDir()), badArchive) {
			t.Fatal("digest mismatch accepted")
		}
	}
}
func TestToolOwnershipAndRetry(t *testing.T) {
	ctx := context.Background()
	d := directory(t)
	t.Setenv("PATH", t.TempDir())
	outside := t.TempDir()
	fake(t, outside, "opencode", "exit 0")
	calls := 0
	fetch := func(ctx context.Context, rel release, dest string) error {
		calls++
		sample, raw := sampleArchive(t, "bin/opencode")
		return unpack(ctx, sample, bytes.NewReader(raw), dest)
	}
	fail := func(context.Context, release, string) error { return downloadFailed }
	if installTool(ctx, d, "opencode", false, fail) == nil || toolPath(d, "opencode") != "" {
		t.Fatal("partial installation")
	}
	if err := installTool(ctx, d, "opencode", false, fetch); err != nil {
		t.Fatal(err)
	}
	if err := installTool(ctx, d, "opencode", false, fetch); err != nil || calls != 1 {
		t.Fatal("not idempotent")
	}
	if path, v := managedTool(d, "opencode"); path == "" || v != releases["opencode"].Version {
		t.Fatal("no managed version")
	}
	if err := removeTool(d, "opencode"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", outside)
	if installTool(ctx, d, "opencode", false, fetch) != nil || calls != 1 || removeTool(d, "opencode") == nil || toolPath(d, "opencode") != filepath.Join(outside, "opencode") {
		t.Fatal("outside tool modified")
	}
	if installTool(ctx, d, "../custom", false, fetch) == nil {
		t.Fatal("custom command accepted")
	}
}
func TestSubscriptionAuth(t *testing.T) {
	for _, tc := range []struct {
		tool, reply string
		ok          bool
	}{
		{"claude", `{"loggedIn":true,"authMethod":"api_key"}`, false},
		{"claude", `{"loggedIn":true,"authMethod":"claude.ai"}`, true},
		{"codex", "Logged in using an API key", false},
		{"codex", "Logged in using ChatGPT", true},
		{"opencode", "OpenAI api", false},
		{"opencode", "OpenAI \x1b[90moauth\n", true},
	} {
		if subscriptionStatus(tc.tool, []byte(tc.reply)) != tc.ok {
			t.Fatal(tc.tool)
		}
	}
	t.Setenv("GEMINI_CLI_HOME", t.TempDir())
	if googleSignIn() {
		t.Fatal("missing auth was accepted")
	}
	t.Setenv("ANTHROPIC_API_KEY", "synthetic")
	if strings.Contains(strings.Join(sessionEnv("claude", true), " "), "synthetic") {
		t.Fatal("key forwarded")
	}
}
func TestSubscriptionDefaults(t *testing.T) {
	dir := directory(t)
	h := newHub(dir)
	srv := httptest.NewServer(h.handler())
	defer srv.Close()
	token := "runner-key"
	if err := h.register(digest(token)); err != nil {
		t.Fatal(err)
	}
	var result ToolPreferences
	call := func(endpoint, key string, p any) error {
		return post(context.Background(), srv.URL, endpoint, key, p, &result)
	}
	p := ToolPreferences{1, []string{"claude", "opencode"}}
	if call("subscriptions", token, p) == nil || call("tool-defaults", "unauthorized", nil) == nil {
		t.Fatal("wrong authorization")
	}
	if call("subscriptions", h.admin, ToolPreferences{1, []string{"shell"}}) == nil || call("subscriptions", h.admin, p) != nil || call("subscriptions", h.admin, p) == nil {
		t.Fatal("version or tool validation")
	}
	if call("tool-defaults", token, nil) != nil || result.Version != 2 || len(result.Tools) != 2 || newHub(dir).tools.Version != 2 {
		t.Fatal(result)
	}
	if validCLIAction(Action{Op: "installCLI", Choice: "claude", Text: "cmd"}) || validCLIAction(Action{Op: "installCLI", Choice: "unknown"}) {
		t.Fatal("invalid command")
	}
}
func TestPinnedArchives(t *testing.T) {
	src := os.Getenv("CUDE_TEST_ARCHIVES")
	if src == "" {
		t.Skip("Set CUDE_TEST_ARCHIVES for optional platform download checks")
	}
	home := directory(t)
	t.Setenv("HOME", home)
	t.Setenv("PATH", "/usr/bin:/bin")

	fetch := func(ctx context.Context, rel release, dest string) error {
		f, err := os.Open(filepath.Join(src, filepath.Base(rel.URL)))
		if err != nil {
			return err
		}
		defer f.Close()
		return unpack(ctx, rel, f, dest)
	}
	for _, key := range []string{"claude", "codex", "gemini", "opencode"} {
		t.Run(key, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			if err := installTool(ctx, home, key, false, fetch); err != nil {
				t.Fatal(err)
			}
			path, v := managedTool(home, key)
			if path == "" {
				t.Fatal("missing executable")
			}
			cmd := toolCommand(ctx, key, path, "--version")
			cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "CI=1", "OPENCODE_DISABLE_MODELS_FETCH=1", "OPENCODE_DISABLE_AUTOUPDATE=1", "DISABLE_AUTOUPDATER=1"}
			cmd.Dir = home
			out, err := cmd.CombinedOutput()
			if err != nil || !strings.Contains(string(out), v) {
				t.Fatalf("version mismatch %v %.140s", err, out)
			}
			t.Log(key, v)
		})
	}
}
