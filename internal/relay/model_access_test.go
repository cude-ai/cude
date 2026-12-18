package relay

import (
	"strings"
	"testing"
)

func TestProviderModelAccess(t *testing.T) {
	for _, tc := range []struct{ engine, model string }{
		{"codex", "gpt55-high"}, {"claude", "fable52-high"}, {"opencode", "opencode"}, {"gemini", "gemini35-flash"},
	} {
		t.Run(tc.engine, func(t *testing.T) {
			r := fixture(t)
			bin := t.TempDir()
			script := strings.Replace(actor, " *'Recommend a development workflow'", ` *'Model access test only'*) result='{"ready":true}';;
 *'Recommend a development workflow'`, 1)
			fake(t, bin, tc.engine, script)
			t.Setenv("PATH", bin)
			r.state.Engines = runtimes()
			a := Action{Op: "verify", Choice: tc.engine, ModelID: tc.model}
			must(t, r, a)
			if r.state.Checked[tc.model].Value != "ok" || r.state.Auth[tc.engine].Value != "ok" {
				t.Fatal("missing verification")
			}
			a.ModelID = "not-installed"
			if command(r, a) == nil {
				t.Fatal("unknown profile")
			}
			a.ModelID = tc.model
			fake(t, bin, tc.engine, strings.Replace(script, `prompt=$(/bin/cat)`, `echo "PRIVATE_MARKER model_not_found" >&2; exit 1`, 1))
			if command(r, a) == nil || r.state.Checked[tc.model].Value != "model-unavailable" || strings.Contains(encoded(r.state), "PRIVATE_MARKER") {
				t.Fatal("incorrect failure status")
			}
			if err := r.save(); err != nil {
				t.Fatal(err)
			}
			clean(t, r)
		})
	}
}
