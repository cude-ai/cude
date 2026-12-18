package relay

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Live checks use the designated Runner user's native CLI login. Never discover
// accounts or invoke an authenticated CLI as part of the default test suite.
func TestProviderLive(t *testing.T) {
	if os.Getenv("CUDE_TEST_LIVE_PROVIDERS") != "dedicated" {
		t.Skip("requires explicit opt-in on a dedicated test Runner")
	}
	probeDedicatedModels(t, os.Getenv("CUDE_TEST_LIVE_MODELS"))
}

func probeDedicatedModels(t *testing.T, selection string) {
	t.Helper()
	r := &runner{o: options{Dir: directory(t), Name: "verification"}, publish: func(State) {}}
	if r.initialize("verification") != nil {
		t.Fatal("unable to initialize disposable state")
	}
	seen := map[string]bool{}
	var profiles []Model
	for _, value := range strings.Split(selection, ",") {
		id := strings.TrimSpace(value)
		m, found := r.state.model(id)
		if !found || seen[id] || id == "" {
			t.Fatal("select unique built-in model IDs")
		}
		seen[id] = true
		profiles = append(profiles, m)
	}
	for _, m := range profiles {
		t.Run(m.ID, func(t *testing.T) {
			err := r.checkModel(t.Context(), Action{Op: "verify", Choice: m.Engine, ModelID: m.ID})
			status := r.state.Checked[m.ID].Value
			if err != nil || status != "ok" || r.state.Auth[m.Engine].Value != "ok" {
				t.Fatalf("%s access check failed (%s)", m.Engine, status)
			}
			entries, err := os.ReadDir(filepath.Join(r.o.Dir, "jobs"))
			if err != nil || len(entries) != 0 {
				t.Fatal("temporary model session was not removed")
			}
		})
	}
}

func TestProviderProbeHarness(t *testing.T) {
	bin := t.TempDir()
	fixture(t)
	script := strings.Replace(actor, " *'Recommend a development workflow'", ` *'Model access test only'*) result='{"ready":true}';;
 *'Recommend a development workflow'`, 1)
	for _, key := range []string{"codex", "opencode", "claude", "gemini"} {
		fake(t, bin, key, script)
	}
	t.Setenv("PATH", bin)
	probeDedicatedModels(t, "gpt55-high,opencode,fable52-high,gemini35-flash")
}

func TestProviderProfileRecheck(t *testing.T) {
	h, s, key, _ := scheduleFixture(t)
	s.Checked = map[string]Status{"codex": {Value: "model-unavailable", At: time.Now().UTC().Format(time.RFC3339Nano)}}
	apiCheck(t, h, "poll", key, s, 200)
	approveFixture(t, h, s)
	if pullFixture(t, h, key, workPoll{Free: true}).Offer != nil || s.recentRejection("codex", time.Now().Add(31*time.Minute)) {
		t.Fatal("profile retry window")
	}
	s.Checked["codex"] = Status{Value: "ok", At: time.Now().UTC().Format(time.RFC3339Nano)}
	apiCheck(t, h, "poll", key, s, 200)
	if pullFixture(t, h, key, workPoll{Free: true}).Offer == nil {
		t.Fatal("re-verified profile remained blocked")
	}
}
