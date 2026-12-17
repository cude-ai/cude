package relay

import (
	"path/filepath"
	"testing"
)

func TestPriorIntegrationFormat(t *testing.T) {
	dir := directory(t)
	store, err := loadIntegrations(dir)
	if err != nil {
		t.Fatal(err)
	}
	cipher, err := store.aead(true)
	if err != nil {
		t.Fatal(err)
	}

	// Create synthetic data with the exact authenticated context used by the previous release.
	fixture := book{Version: 7, Connections: map[string]connection{"github": {Auth: credentials{Access: "example"}}}}
	raw := cipher.Seal(nil, nil, []byte(encoded(fixture)), []byte("Devrelay integrations 1"))
	if err := writePrivate(filepath.Join(dir, "integrations.bin"), raw); err != nil {
		t.Fatal(err)
	}
	reopened, err := loadIntegrations(dir)
	if err != nil || reopened.data.Version != 7 || reopened.data.Connections["github"].Auth.Access != "example" {
		t.Fatal("Could not read the previous integration format")
	}
}

func TestWebsiteDoesNotSetHubOrigin(t *testing.T) {
	t.Setenv("CUDE_PUBLIC_URL", "")
	t.Setenv("DEVRELAY_PUBLIC_URL", "https://old.invalid")
	store, err := loadIntegrations(directory(t))
	if err != nil {
		t.Fatal(err)
	}
	store.configure("http://127.0.0.1:7411")
	if got := store.settings["github"].redirect; got != "http://127.0.0.1:7411/oauth/github/callback" {
		t.Fatal("Expected a callback on the local instance")
	}
	t.Setenv("CUDE_PUBLIC_URL", "https://team.example")
	store.configure("http://127.0.0.1:7411")
	if got := store.settings["github"].redirect; got != "https://team.example/oauth/github/callback" {
		t.Fatal("Expected the configured public hub origin")
	}
	if !downloadName.MatchString("cude-linux-arm64") || downloadName.MatchString("devrelay-linux-arm64") {
		t.Fatal("Unexpected CLI download name")
	}
}
