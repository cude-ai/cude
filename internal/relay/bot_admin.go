package relay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

const botSocket = "/run/cude/bot.sock"
const botInputLimit = 24 << 10

// Operator actions use a private socket inside the running Hub container.
// The public HTTP server, browser, MCP and Runner cannot provision identities.
type botStore struct {
	mu       sync.Mutex
	bindings map[botScope]*botBinding
}
type botScope struct {
	Machine    string `json:"machine"`
	Project    string `json:"project"`
	Repository string `json:"repository"`
}
type botIdentity struct {
	botScope
	Branch         string `json:"branch"`
	AppID          int64  `json:"appId,omitempty"`
	InstallationID int64  `json:"installationId,omitempty"`
	OwnerID        int64  `json:"ownerId,omitempty"`
	UserID         int64  `json:"userId,omitempty"`
	TokenID        int64  `json:"tokenId,omitempty"`
}
type botConfig struct {
	botIdentity
	Secret string `json:"secret"`
}
type botStatus struct {
	botIdentity
	Expires time.Time `json:"expires"`
}
type botBinding struct {
	status   botStatus
	secret   string
	timer    *time.Timer
	checking bool
}

var botInputError = errors.New("Check the bot configuration, project identifiers and read-only sandbox credential.")
var botUnavailable = errors.New("No current bot binding for this project, repository and destination.")
var botBusy = errors.New("A check is already running for this binding.")

func (s botScope) valid() bool {
	return flowKey.MatchString(s.Machine) && flowKey.MatchString(s.Project) && repositoryID.MatchString(s.Repository)
}
func (c botConfig) valid() bool {
	if !c.botScope.valid() || !validRepositoryBranch(c.Repository, c.Branch) || !sourceText(c.Branch) {
		return false
	}
	if strings.HasPrefix(c.Repository, "github:") {
		return c.AppID > 0 && c.OwnerID > 0 && c.InstallationID > 0 && c.UserID == 0 && c.TokenID == 0 && botSigningKey(c.Secret) != nil
	}
	return c.AppID == 0 && c.OwnerID == 0 && c.InstallationID == 0 && c.UserID > 0 && c.TokenID > 0 && botToken(c.Secret)
}

func (h *hub) setBot(c botConfig) (botStatus, error) {
	if !c.valid() {
		return botStatus{}, botInputError
	}
	b := h.integrations
	b.mu.Lock()
	defer b.mu.Unlock()
	m, err := h.mcpMachine(c.Machine)
	if err != nil || !m.Online || m.Pending || m.RecordProblem != "" || m.State.Phase != "active" || !m.State.SupportsGitPlan || m.State.Current.ID != c.Project || m.State.readOnlyProject() || m.State.Plan == nil || m.State.Plan.ID != c.Project {
		return botStatus{}, errors.New("Open the active project on a connected, up-to-date Runner first.")
	}
	if m.State.Plan.Kind == "connected" && !slices.Contains(m.State.Plan.ResourceKeys, c.Repository) {
		return botStatus{}, invalidConnection
	}
	allowed := slices.ContainsFunc(b.sources(), func(src Source) bool { return src.Key == c.Repository })
	if !allowed {
		return botStatus{}, invalidConnection
	}
	k := c.botScope
	s := &h.bots
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.bindings == nil {
		s.bindings = map[botScope]*botBinding{}
	}
	old := s.bindings[k]
	if old == nil && len(s.bindings) >= 64 {
		return botStatus{}, errors.New("Remove a bot binding before adding another.")
	}
	if h.access.record(localAdmin, "Set sandbox bot · "+k.Machine+" · "+k.Project+" · "+k.Repository) != nil {
		return botStatus{}, accessFailure
	}
	if old != nil {
		old.timer.Stop()
	}
	v := &botBinding{status: botStatus{c.botIdentity, time.Now().UTC().Add(time.Hour)}, secret: c.Secret}
	s.bindings[k] = v
	v.timer = time.AfterFunc(time.Hour, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.bindings[k] == v {
			delete(s.bindings, k)
		}
	})
	return v.status, nil
}

func (h *hub) removeBot(k botScope) error {
	s := &h.bots
	s.mu.Lock()
	defer s.mu.Unlock()
	if v := s.bindings[k]; v != nil {
		delete(s.bindings, k)
		v.timer.Stop()
		if h.access.record(localAdmin, "Removed sandbox bot · "+k.Machine+" · "+k.Project+" · "+k.Repository) != nil {
			return accessFailure
		}
	}
	return nil
}
func (s *botStore) drop(match func(botScope) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.bindings {
		if match(k) {
			v.timer.Stop()
			delete(s.bindings, k)
		}
	}
}
func (s *botStore) list() []botStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := []botStatus{}
	for _, v := range s.bindings {
		if time.Now().Before(v.status.Expires) {
			rows = append(rows, v.status)
		}
	}
	slices.SortFunc(rows, func(a, b botStatus) int { return strings.Compare(encoded(a.botScope), encoded(b.botScope)) })
	return rows
}
func (s *botStore) acquire(k botScope, branch string) (*botBinding, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.bindings[k]
	if v == nil || v.status.Branch != branch || !time.Now().Before(v.status.Expires) {
		return nil, botUnavailable
	}
	if v.checking {
		return nil, botBusy
	}
	v.checking = true
	return v, nil
}
func (s *botStore) release(v *botBinding) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v.checking = false
}
func (s *botStore) current(v *botBinding) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bindings[v.status.botScope] == v && time.Now().Before(v.status.Expires)
}

func (h *hub) botCommand(ctx context.Context, op string, input io.Reader) (any, error) {
	d := json.NewDecoder(input)
	d.DisallowUnknownFields()
	valid := func(v any) bool { return d.Decode(v) == nil && d.Decode(new(any)) == io.EOF }
	switch op {
	case "list":
		return h.bots.list(), nil
	case "set":
		var c botConfig
		if valid(&c) {
			return h.setBot(c)
		}
	case "remove":
		var k botScope
		if valid(&k) && k.valid() {
			return fields{"removed": true}, h.removeBot(k)
		}
	case "status":
		var q gitStatusInput
		if valid(&q) {
			return h.gitStatus(ctx, q, localAdmin, "")
		}
	case "check":
		var q gitPreflightInput
		if valid(&q) {
			return h.gitPreflight(ctx, q, localAdmin, "")
		}
	}
	return nil, botInputError
}

func (h *hub) startBotControl(path string) (*http.Server, error) {
	// /run/cude is private tmpfs. Remove only a stale Unix socket on restart.
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSocket != 0 {
		if err = os.Remove(path); err != nil {
			return nil, err
		}
	}
	l, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err = os.Chmod(path, 0600); err != nil {
		l.Close()
		return nil, err
	}
	srv := &http.Server{ReadTimeout: 5 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			w.WriteHeader(405)
			return
		}
		target := h
		op := strings.TrimPrefix(r.URL.Path, "/")
		if strings.HasPrefix(op, "o/") {
			id, cmd, ok := strings.Cut(strings.TrimPrefix(op, "o/"), "/")
			if !ok || !organizationID.MatchString(id) || h.organizations == nil {
				w.WriteHeader(400)
				return
			}
			e := h.organizations.lookup(id)
			if e == nil {
				w.WriteHeader(400)
				return
			}
			target = e.hub
			op = cmd
		}
		v, e := target.botCommand(r.Context(), op, http.MaxBytesReader(w, r.Body, botInputLimit))
		if e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		json.NewEncoder(w).Encode(v)
	})}
	go srv.Serve(l)
	return srv, nil
}

func runBotControl(path, op string, in io.Reader, out io.Writer) error {
	endpoint := op
	if strings.HasPrefix(op, "o/") {
		id, cmd, ok := strings.Cut(strings.TrimPrefix(op, "o/"), "/")
		if !ok || !organizationID.MatchString(id) {
			return botInputError
		}
		op = cmd
	}
	if !slices.Contains([]string{"set", "list", "remove", "check", "status"}, op) {
		return botInputError
	}
	if op == "list" {
		in = http.NoBody
	}
	transport := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", path)
	}}
	client := &http.Client{Transport: transport, Timeout: 16 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Post("http://hub/"+endpoint, "application/json", io.LimitReader(in, botInputLimit+1))
	if err != nil {
		return errors.New("Cannot reach the in-container bot control socket.")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 256))
		return fmt.Errorf("Bot request failed. %s", strings.TrimSpace(string(body)))
	}
	_, err = io.Copy(out, io.LimitReader(res.Body, 128<<10))
	return err
}
