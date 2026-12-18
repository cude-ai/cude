package relay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Model struct{ ID, Engine, Name, Effort, Label string }
type Status struct{ Value, At string }
type Routes map[string][]string

var quota = errors.New("Usage limit reached. Choose another model or wait for the quota to reset.")
var skipped = errors.New("manual switch")
var loginFailed = errors.New("Authentication failed. Sign in as the runner user on this machine and try again.")
var authPattern = regexp.MustCompile(`(?i)(authentication (failed|required)|unauthenticated|not (logged|signed) in|please (log|sign) in|invalid[_ -](api[_ -]key|credentials)|(?:http|status|error|code)[^0-9]{0,8}401\b)`)
var quotaPattern = regexp.MustCompile(`(?i)(usage[_ -]limit[_ -](reached|exceeded)|rate[_ -]limit(ed|ing|[_ -]error|[_ -]exceeded|[_ -]reached)|too many requests|insufficient_quota|quota[_ -](exceeded|exhausted)|resource_exhausted|exceeded (your |the )?(current )?quota|hit (your |the )?(usage |session |weekly |monthly |claude )?limit|out of (usage |extra )?(credits|quota)|you.re out of usage|reached (your |the )?(usage |session |weekly |monthly )?limit|(?:http|status|error|code)[^0-9]{0,8}429\b)`)

func nowUTC() string { return time.Now().UTC().Format(time.RFC3339) }
func defaults() []Model {
	return []Model{
		{"claude", "claude", "", "", "Claude · CLI default"},
		{"fable52-high", "claude", "claude-fable-5-2", "high", "Claude Fable 5.2 · high"},
		{"opus55-high", "claude", "claude-opus-5-5", "high", "Claude Opus 5.5 · high"},
		{"sonnet55", "claude", "claude-sonnet-5-5", "", "Claude Sonnet 5.5"},
		{"codex", "codex", "", "", "Codex · CLI default"},
		{"gpt55-high", "codex", "gpt-5.5", "high", "Codex · GPT-5.5 · high"},
		{"gpt53-medium", "codex", "gpt-5.3-codex", "medium", "Codex · GPT-5.3 Codex · medium"},
		{"opencode", "opencode", "openai/gpt-5.5", "", "OpenCode · GPT-5.5"},
		{"gemini", "gemini", "", "", "Gemini · CLI default"},
		{"gemini35-flash", "gemini", "gemini-3.5-flash", "", "Gemini 3.5 Flash"},
		{"gemini38-flash", "gemini", "gemini-3.8-flash", "", "Gemini 3.8 Flash"},
	}
}
func catalog(dir string) ([]Model, error) {
	list := defaults()
	raw, err := os.ReadFile(filepath.Join(dir, "models.json"))
	if os.IsNotExist(err) {
		return list, nil
	}
	var custom []Model
	if err != nil || len(raw) > 32768 || json.Unmarshal(raw, &custom) != nil || len(custom) > 50 {
		return nil, errors.New("invalid models.json")
	}
	id := regexp.MustCompile("^[a-z][a-z0-9-]{0,18}$")
	name := regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]{0,95}$")
	for _, m := range custom {
		validName := name.MatchString(m.Name)
		if m.Engine == "opencode" {
			validName = strings.HasPrefix(m.Name, "openai/") && name.MatchString(strings.TrimPrefix(m.Name, "openai/"))
		}
		if !id.MatchString(m.ID) || !validName || len(m.Label) > 100 || m.Label == "" || (m.Engine != "codex" && m.Engine != "claude" && m.Engine != "gemini" && m.Engine != "opencode") || (m.Effort != "" && (m.Engine == "gemini" || m.Engine == "opencode" || (m.Effort != "low" && m.Effort != "medium" && m.Effort != "high" && m.Effort != "xhigh"))) {
			return nil, errors.New("invalid model profile")
		}
		for _, prev := range list {
			if prev.ID == m.ID {
				return nil, errors.New("duplicate model profile")
			}
		}
		list = append(list, m)
	}
	return list, nil
}
func (s State) model(id string) (Model, bool) {
	for _, m := range s.Models {
		if id == m.ID {
			return m, true
		}
	}
	return Model{}, false
}
func (s *State) auth(k, v string) {
	if s.Auth == nil {
		s.Auth = map[string]Status{}
	}
	s.Auth[k] = Status{v, time.Now().UTC().Format(time.RFC3339Nano)}
}
func (r *runner) probeAuth(ctx context.Context, single string) error {
	return r.probe(ctx, single, single != "")
}
func (r *runner) probeOneWithoutRequest(ctx context.Context, key string) error {
	return r.probe(ctx, key, false)
}
func (r *runner) probe(ctx context.Context, single string, explicit bool) error {
	s := &r.state
	s.Engines = runtimes(r.o.Dir)
	for _, e := range s.Engines {
		if single != "" && single != e.Key {
			continue
		}
		if !e.Installed {
			s.auth(e.Key, "missing")
			continue
		}
		billable := e.Key == "gemini"
		if billable && !explicit {
			if !googleSignIn() {
				s.auth(e.Key, "login")
				continue
			}
			if s.Auth[e.Key].Value == "login" {
				s.auth(e.Key, "unknown")
			}
			if s.Auth[e.Key].Value == "" || s.Auth[e.Key].Value == "missing" {
				s.auth(e.Key, "unknown")
			}
			continue
		}
		err := withSession(ctx, r.o.Dir, e.Key, func(client session) error {
			if !billable {
				return nil
			}
			var reply struct{ Ready bool }
			if err := client.ask(ctx, `Authentication test only. Reply {"ready":true}.`, &reply); err != nil {
				return err
			}
			if !reply.Ready {
				return loginFailed
			}
			return nil
		})
		switch {
		case err == nil:
			s.auth(e.Key, "ok")
		case errors.Is(err, quota):
			s.auth(e.Key, "quota")
		case errors.Is(err, loginFailed):
			s.auth(e.Key, "login")
		default:
			s.auth(e.Key, "unknown")
		}
		if single != "" {
			return err
		}
	}
	return nil
}

// Fail over one bounded, tool-free inference step. Never replay previous accepted stages.
func (r *runner) invoke(ctx context.Context, role string, fn func(context.Context, session) error) error {
	s := &r.state
	run, found := r.runs[role]
	if !found || len(run.Profiles) < 1 || len(run.Profiles) > 3 {
		return errors.New("Configure the assigned agent before running this step.")
	}
	if run.Spec.ID != "" {
		r.message(fmt.Sprintf("%s · spec v%d", run.Spec.Name, run.Spec.Revision))
		role = run.Spec.Name
	}
	defer func() { s.Attempt = ""; s.Next = ""; s.Using = "" }()
	for n, profile := range run.Profiles {
		id := profile.ID
		if ctx.Err() != nil {
			return ctx.Err()
		}
		model, ok := s.model(id)
		if !ok || model != profile {
			return errors.New("Check the model configuration.")
		}
		if r.worker != nil {
			r.worker.provider = model.Engine
			r.worker.profile = model.ID
		}
		s.Attempt = token(8)
		s.Using = model.Label
		s.Next = ""
		if n+1 < len(run.Profiles) {
			if next, found := s.model(run.Profiles[n+1].ID); found {
				s.Next = next.Label
			}
		}
		r.stage(role + " · " + model.Label)
		sub, cancel := context.WithCancelCause(ctx)
		if s.Next != "" && r.jump != nil {
			go func(attempt string) {
				for {
					select {
					case <-sub.Done():
						return
					case target := <-r.jump:
						if attempt == target {
							cancel(skipped)
							return
						}
					}
				}
			}(s.Attempt)
		}
		err := r.agentSession(sub, run.Spec, model, func(client session) error {
			client.profile = model
			client.spec = run.Spec
			return fn(sub, client)
		})
		manual := errors.Is(context.Cause(sub), skipped)
		cancel(nil)
		if errors.Is(err, errRunCleanup) || errors.Is(err, errExecution) {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if s.Checked == nil {
			s.Checked = map[string]Status{}
		}
		switch {
		case err == nil:
			s.auth(model.Engine, "ok")
			s.Checked[id] = Status{"ok", nowUTC()}
			if r.worker != nil {
				r.worker.verified = uniqueAppend(r.worker.verified, id)
			}
			r.message(role + " · " + model.Label + " completed the step")
			return nil
		case manual:
			r.message(role + " · switched to the next model manually")
		case errors.Is(err, quota):
			s.Checked[id] = Status{"quota", nowUTC()}
			r.message(role + " · " + model.Label + " reached its usage limit")
			if s.Next == "" {
				return err
			}
		default:
			if errors.Is(err, loginFailed) {
				s.auth(model.Engine, "login")
			} else {
				s.Checked[id] = Status{"unknown", nowUTC()}
			}
			return fmt.Errorf("%s · %w", model.Label, err)
		}
		if s.Next != "" {
			r.message("Next model · " + s.Next)
		}
	}
	return quota
}
