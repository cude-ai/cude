package relay

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"time"
)

// A browser read is independent of task delivery. Only the HTTP request owns
// the reply. Never include a page in the workspace, registry or project snapshots.
const executionPageSize = 20
const maxExecutionReaders = 4

type executionQuery struct {
	Machine, Project, Before, Run string
}

type executionRead struct {
	executionQuery
	Ticket string
}

type executionPage struct {
	Runs    []executionRecord `json:"runs"`
	More    bool              `json:"more"`
	Partial bool              `json:"partial"`
}

type executionReply struct {
	Ticket string
	Page   *executionPage
}

type executionReader struct {
	read   executionRead
	sent   bool
	result chan *executionPage
}

func (q executionQuery) valid() bool {
	return flowKey.MatchString(q.Machine) && flowKey.MatchString(q.Project) &&
		(q.Run == "" || executionFile.MatchString(q.Run+".json")) &&
		(q.Before == "" || q.Run == "" && executionFile.MatchString(q.Before+".json"))
}
func (s State) shares(q executionQuery) bool {
	return s.ShareExecutions && s.ID == q.Machine && s.registeredProject(q.Project) != nil
}

func validCleanup(s string) bool {
	return s == "removed" || s == "needs-attention" || s == "pending"
}

func validOutcome(s string) bool {
	switch s {
	case "running", "succeeded", "failed", "canceled", "timed-out", "interrupted", "quota", "provider-busy", "model-unavailable", "invalid-response", "switched", "login-required", "review", "blocked":
		return true
	}
	return false
}

// Only the schema's identifiers, timestamps, statuses and measurements can
// cross this boundary, even if a local JSON file has been edited.
func (q executionQuery) accepts(x executionRecord) bool {
	if x.Runner != q.Machine || x.Project != q.Project || !executionFile.MatchString(x.ID+".json") ||
		q.Run != "" && x.ID != q.Run || q.Before != "" && x.ID >= q.Before ||
		x.Started.IsZero() || !validCleanup(x.Cleanup) || !validOutcome(x.Outcome) ||
		x.Task != "" && !flowKey.MatchString(x.Task) || !slices.Contains([]string{"task", "planTasks", "askTask", "scanProfile", "runChecks"}, x.Operation) ||
		x.Bytes != nil && *x.Bytes < 0 || x.Attempts == nil || len(x.Attempts) > 256 {
		return false
	}
	switch x.Workspace {
	case "temporary":
		if x.Repository != "" || x.Base != "" {
			return false
		}
	case "snapshot", "worktree", "inventory":
		if !repositoryID.MatchString(x.Repository) || !revisionID.MatchString(x.Base) {
			return false
		}
	default:
		return false
	}
	seen := map[string]bool{}
	for _, a := range x.Attempts {
		if !flowKey.MatchString(a.ID) || seen[a.ID] || a.Agent != "" && !flowKey.MatchString(a.Agent) ||
			!flowKey.MatchString(a.Model) || !knownTool(a.Engine) || !validCleanup(a.Cleanup) ||
			!validOutcome(a.Outcome) || a.Started.IsZero() ||
			a.CPU != nil && *a.CPU < 0 || a.RSS != nil && *a.RSS < 0 || a.SessionBytes != nil && *a.SessionBytes < 0 {
			return false
		}
		seen[a.ID] = true
	}
	return true
}

func (q executionQuery) page(ctx context.Context, data string) *executionPage {
	entries, err := executionFiles(data)
	if err != nil {
		return nil
	}
	p := &executionPage{Runs: []executionRecord{}}
	for i := len(entries) - 1; i >= 0; i-- {
		if ctx.Err() != nil {
			return nil
		}
		name := entries[i].Name()
		if !executionFile.MatchString(name) || q.Run != "" && name != q.Run+".json" || q.Before != "" && name >= q.Before+".json" {
			continue
		}
		x, e := loadExecution(filepath.Join(data, "executions", name))
		if e != nil {
			p.Partial = true
			continue
		}
		if x.Project != q.Project || x.Runner != q.Machine {
			continue
		}
		if !q.accepts(x.executionRecord) {
			p.Partial = true
			continue
		}
		if len(p.Runs) == executionPageSize {
			p.More = true
			break
		}
		p.Runs = append(p.Runs, x.executionRecord)
	}
	return p
}

func (m *machine) executionReads() []executionRead {
	var reads []executionRead
	for _, v := range m.readers {
		if !m.State.shares(v.read.executionQuery) {
			select {
			case v.result <- nil:
			default:
			}
		} else if !v.sent {
			v.sent = true
			reads = append(reads, v.read)
		}
	}
	return reads
}

// Called after workspace authentication. Every workspace member has the
// same project read access. Never hold the Hub mutex while waiting for I/O.
func (h *hub) executions(w http.ResponseWriter, r *http.Request, d *json.Decoder) {
	var q executionQuery
	if d.Decode(&q) != nil || !q.valid() {
		w.WriteHeader(400)
		return
	}
	h.mu.Lock()
	m := h.machines[q.Machine]
	if m == nil || !m.State.shares(q) || !h.known(m.hash) {
		h.mu.Unlock()
		w.WriteHeader(404)
		return
	}
	if time.Since(m.seen) >= 12*time.Second || len(m.readers) >= maxExecutionReaders {
		h.mu.Unlock()
		w.WriteHeader(503)
		return
	}
	if m.readers == nil {
		m.readers = map[string]*executionReader{}
	}
	ticket := token(16)
	v := &executionReader{read: executionRead{q, ticket}, result: make(chan *executionPage, 1)}
	m.readers[ticket] = v
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(m.readers, ticket)
		h.mu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	select {
	case <-ctx.Done():
		w.WriteHeader(504)
	case p := <-v.result:
		h.mu.Lock()
		allowed := h.machines[q.Machine] == m && m.State.shares(q) && h.known(m.hash)
		h.mu.Unlock()
		if !allowed || p == nil {
			w.WriteHeader(503)
			return
		}
		json.NewEncoder(w).Encode(p)
	}
}

func (h *hub) receiveExecutions(w http.ResponseWriter, d *json.Decoder, key string) {
	hash := digest(key)
	if !h.known(hash) {
		w.WriteHeader(403)
		return
	}
	var v executionReply
	if d.Decode(&v) != nil {
		w.WriteHeader(400)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	m := h.machines[hash[:16]]
	if m == nil || !equal(m.hash, hash) || !h.known(hash) {
		w.WriteHeader(403)
		return
	}
	reader := m.readers[v.Ticket]
	if reader == nil || !reader.sent || !m.State.shares(reader.read.executionQuery) {
		w.WriteHeader(404)
		return
	}
	if p := v.Page; p != nil {
		if p.Runs == nil || len(p.Runs) > executionPageSize || p.More && len(p.Runs) != executionPageSize {
			w.WriteHeader(400)
			return
		}
		for i, x := range p.Runs {
			if !reader.read.accepts(x) || i > 0 && x.ID >= p.Runs[i-1].ID {
				w.WriteHeader(400)
				return
			}
		}
	}
	select {
	case reader.result <- v.Page:
		delete(m.readers, v.Ticket)
		json.NewEncoder(w).Encode(true)
	default:
		w.WriteHeader(409)
	}
}

// Run reads outside the heartbeat so disk access cannot delay cancellation.
// Each read expires with the request and never consumes a development slot.
func serveExecutionReads(ctx context.Context, o options, key string, s State, reads []executionRead, slots chan struct{}) {
	if !o.ShareExecutions {
		return
	}
	for _, q := range reads {
		if !q.valid() || !s.shares(q.executionQuery) || !flowKey.MatchString(q.Ticket) {
			continue
		}
		select {
		case slots <- struct{}{}:
			go func() {
				defer func() { <-slots }()
				sub, cancel := context.WithTimeout(ctx, 6*time.Second)
				defer cancel()
				reply := executionReply{q.Ticket, q.page(sub, o.Dir)}
				var ok bool
				_ = post(sub, o.Hub, "execution-report", key, reply, &ok)
			}()
		default:
			return
		}
	}
}
