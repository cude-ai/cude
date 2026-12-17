package relay

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func conversationFixture(t *testing.T, script string) (*hub, *runner, Action) {
	t.Helper()
	h := testWorkspace(t)
	r := fixture(t)
	bin := t.TempDir()
	fake(t, bin, "codex", `if test "$1" = login; then echo "Logged in using ChatGPT"; exit 0; fi
`+script)
	t.Setenv("PATH", bin)
	r.state.Engines = runtimes()
	r.state.auth("codex", "ok")
	must(t, r, Action{Op: "explore"})
	flow := templates()[1]
	must(t, r, Action{Op: "install", Workflow: &flow, Text: "Example"})
	must(t, r, Action{Op: "add", Text: "Validate user input", Priority: "P1", Criteria: "Return a client error"})
	must(t, r, Action{Op: "add", Text: "Different private task", Priority: "P2"})
	h.machines[r.state.ID] = &machine{State: r.state, seen: time.Now()}
	for _, id := range []string{"developer", "reviewer", "product-owner"} {
		applyChange(t, h, AgentChange{Op: "assign", Machine: r.state.ID, AgentID: id})
		applyChange(t, h, AgentChange{Op: "configure", Machine: r.state.ID, AgentID: id, Profiles: runFor(id, "codex").Profiles})
	}
	return h, r, Action{Op: "askTask", Machine: r.state.ID, Version: r.state.Version, PlanID: r.state.Current.ID, TaskID: r.state.Tasks[0].ID, Recipient: r.state.Plan.Roles[0], Text: "Which boundary cases?", MessageID: token(16), CatalogVersion: h.catalog.Version}
}

func TestConversationIsReadOnlyAndPersistent(t *testing.T) {
	h, r, a := conversationFixture(t, `input=$(/bin/cat)
case "$input" in *'Different private task'*) exit 4 ;; esac
for text in 'Return a client error' 'candidate body' 'Which boundary cases?' 'private task note'; do
  case "$input" in *"$text"*) ;; *) exit 3 ;; esac
done
case "$input" in
  *'Second question'*'First reply'*) echo '{"answer":"Follow-up reply"}' ;;
  *'Second question'*) exit 5 ;;
  *) echo '{"answer":"First reply"}' ;;
esac`)
	task := &r.state.Tasks[0]
	task.Status = "review"
	task.Results = []Result{{Text: "private task note"}}
	task.Code = "candidate body"
	before := *task
	followup := a
	if e := h.catalog.prepare(r.state, &a); e != nil {
		t.Fatal(e)
	}
	must(t, r, a)
	if len(task.Conversation) != 1 || task.Conversation[0].AgentID != "developer" || task.Conversation[0].Model == "" || task.Conversation[0].SpecRevision != 1 {
		t.Fatal("Missing reply provenance")
	}
	if err := command(r, a); err == nil {
		t.Fatal("Duplicate message accepted")
	}
	followup.MessageID = token(16)
	followup.Recipient = r.state.Plan.Roles[1]
	followup.Text = "Second question"
	if e := h.catalog.prepare(r.state, &followup); e != nil {
		t.Fatal(e)
	}
	must(t, r, followup)
	if len(task.Conversation) != 2 || task.Conversation[1].AgentID != "reviewer" || task.Conversation[1].Answer != "Follow-up reply" || len(r.state.Tasks[1].Conversation) != 0 {
		t.Fatal("Conversation lost task identity")
	}
	if strings.Contains(encoded(r.state.Events), "First reply") || strings.Contains(encoded(r.state.Events), a.Text) {
		t.Fatal("Transcript leaked into activity")
	}
	withoutChat := *task
	withoutChat.Conversation = nil
	if encoded(withoutChat) != encoded(before) {
		t.Fatal("Conversation changed a draft or review decision")
	}
	project := r.state.Current.ID
	must(t, r, Action{Op: "new"})
	must(t, r, Action{Op: "open", PlanID: project})
	if len(r.state.Tasks[0].Conversation) != 2 {
		t.Fatal("Board lost discussion")
	}
	if info, err := os.Stat(filepath.Join(r.state.Path, "board.json")); err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("Board not private")
	}
}

func TestConversationScopeAndAuthorization(t *testing.T) {
	h, r, good := conversationFixture(t, "exit 1")
	for _, change := range []func(*Action){
		func(a *Action) { a.PlanID = "other" }, func(a *Action) { a.TaskID = "missing" },
		func(a *Action) { a.Recipient = "not-assigned" }, func(a *Action) { a.CatalogVersion++ },
		func(a *Action) { a.Text = "  " }, func(a *Action) { a.Text = strings.Repeat("x", 1501) },
		func(a *Action) { a.MessageID = "invalid" }, func(a *Action) { a.ModelID = "codex" },
		func(a *Action) { a.Runs = AgentRuns{a.Recipient: runFor("developer", "codex")} },
	} {
		a := good
		change(&a)
		apiCheck(t, h, "action", h.admin, a, 409)
	}
	old := r.state
	old.SupportsConversation = false
	a := good
	if h.catalog.prepare(old, &a) == nil {
		t.Fatal("Legacy runner received a chat request")
	}
	r.state.auth("codex", "login")
	a = good
	if h.catalog.prepare(r.state, &a) == nil {
		t.Fatal("Signed-out model was selected")
	}
	r.state.auth("codex", "ok")
	a = good
	a.Recipient = "Product Owner"
	apiCheck(t, h, "action", h.admin, a, 200)
	req := h.machines[a.Machine].next
	if len(req.Runs) != 1 || req.Runs[a.Recipient].Spec.ID != "product-owner" || len(req.Sources) > 0 {
		t.Fatal("Incorrect agent selection")
	}
}

func TestConversationFailureAndCancellation(t *testing.T) {
	h, r, a := conversationFixture(t, `echo '{"answer":"unexpected","approve":true}'`)
	if e := h.catalog.prepare(r.state, &a); e != nil {
		t.Fatal(e)
	}
	before := encoded(r.state.Tasks)
	if command(r, a) == nil || before != encoded(r.state.Tasks) {
		t.Fatal("Accepted invalid agent output")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a.Version = r.state.Version
	if r.apply(ctx, a) == nil || before != encoded(r.state.Tasks) {
		t.Fatal("Canceled message committed")
	}
}

func TestConversationRetentionAndFallback(t *testing.T) {
	h, r, a := conversationFixture(t, `case "$*" in *gpt-5.5*) echo "rate limit exceeded" >&2; exit 1 ;; esac
input=$(/bin/cat)
case "$input" in *'OLD EXCHANGE'*) exit 9 ;; esac
echo '{"answer":"Using the fallback"}'`)
	for i := 0; i < retainedExchanges; i++ {
		msg := "Recent"
		if i < retainedExchanges-contextExchanges {
			msg = "OLD EXCHANGE"
		}
		r.state.Tasks[0].Conversation = append(r.state.Tasks[0].Conversation, TaskTurn{ID: token(16), Question: msg})
	}
	applyChange(t, h, AgentChange{Op: "configure", Machine: r.state.ID, AgentID: "developer", Profiles: runFor("developer", "gpt55-high", "codex").Profiles})
	a.CatalogVersion = h.catalog.Version
	if e := h.catalog.prepare(r.state, &a); e != nil {
		t.Fatal(e)
	}
	must(t, r, a)
	task := r.state.Tasks[0]
	if len(task.Conversation) != retainedExchanges || !task.EarlierTurns || task.Conversation[retainedExchanges-1].Model != a.Runs[a.Recipient].Profiles[1].Label || r.state.Checked["gpt55-high"].Value != "quota" {
		t.Fatal("Incorrect transcript window or fallback model")
	}
}

func TestConversationCLIFailure(t *testing.T) {
	h, r, a := conversationFixture(t, "echo 'network error' >&2; exit 1")
	if err := h.catalog.prepare(r.state, &a); err != nil {
		t.Fatal(err)
	}
	before := encoded(r.state.Tasks)
	if command(r, a) == nil || before != encoded(r.state.Tasks) {
		t.Fatal("Failed CLI changed the board")
	}
}
