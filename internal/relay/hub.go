package relay

import (
	"context"
	"crypto/subtle"
	"cude.ai/platform/ui"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type machine struct {
	refreshing      bool
	readers         map[string]*executionReader
	heads           map[string]recordHead
	fetch           string
	Records         map[string]recordRef `json:",omitempty"`
	RecordProblem   string               `json:",omitempty"`
	hash            string
	jump            string
	State           State
	Online, Pending bool
	seen            time.Time
	next            *Action
	nextActor       Actor
	nextClient      string
	cancel          bool
	stopRef         string
}
type hub struct {
	started          time.Time
	organizations    *organizationDirectory
	orgID            string
	schedule         *scheduler
	bots             botStore
	records          *recordStore
	access           *accessStore
	pairActor        Actor
	tools            ToolPreferences
	integrations     *integrationStore
	downloads        string
	catalog          AgentCatalog
	catalogErr       error
	mu               sync.Mutex
	admin, code, dir string
	expires          time.Time
	machines         map[string]*machine
}

func newHub(dir string) *hub {
	h := &hub{started: time.Now(), admin: token(32), dir: dir, machines: map[string]*machine{}}
	h.catalogErr = h.loadTools()
	if h.catalogErr == nil {
		h.catalogErr = h.loadCatalog()
	}
	if h.catalogErr == nil {
		h.catalogErr = h.restoreRegistry()
	}
	if h.catalogErr == nil {
		h.integrations, h.catalogErr = loadIntegrations(dir)
	}
	if h.catalogErr == nil {
		h.access, h.catalogErr = openAccess(dir)
		h.integrations.access = h.access
		if h.catalogErr == nil && !h.integrations.validBinding() {
			h.catalogErr = storageFailure
		}
		h.integrations.bots = &h.bots
	}
	return h
}
func equal(a, b string) bool {
	return len(b) > 0 && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
func (h *hub) register(hash string) error {
	if !hashPattern.MatchString(hash) || h.revoked(hash) {
		return errors.New("Runner credential revoked. Pair again with a fresh key.")
	}
	if h.known(hash) {
		return nil
	}
	return writePrivate(filepath.Join(h.dir, "registry", hash), []byte("registered\n"))
}
func (h *hub) known(hash string) bool {
	if !hashPattern.MatchString(hash) {
		return false
	}
	info, err := os.Lstat(filepath.Join(h.dir, "registry", hash))
	return err == nil && info.Mode().IsRegular() && !h.revoked(hash)
}

type response struct {
	Scheduled      bool            `json:",omitempty"`
	Refresh        *board          `json:",omitempty"`
	ReadExecutions []executionRead `json:",omitempty"`
	Fetch          string          `json:",omitempty"`
	Jump           string
	Command        *Action
	Cancel         bool
	StopRef        string `json:",omitempty"`
}

func (h *hub) handler() http.Handler {
	if h.organizations != nil && h.orgID == defaultOrganization {
		return h.organizations
	}
	return h.organizationHandler()
}
func (h *hub) organizationHandler() http.Handler {
	web, _ := fs.Sub(ui.Assets, "dist")
	static := http.FileServer(http.FS(web))
	remote := sync.OnceValue(h.mcpHandler)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'; object-src 'none'")
		if r.URL.Path == "/mcp" {
			remote().ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/auth/") {
			h.access.authHTTP(w, r)
			return
		}
		if r.URL.Path == "/healthz" || r.URL.Path == "/livez" || r.URL.Path == "/readyz" {
			h.healthHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/downloads/") {
			serveDownload(w, r, h.downloads)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/oauth/") {
			h.integrations.callback(w, r)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			static.ServeHTTP(w, r)
			return
		}
		if !h.requestScope(r) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		auth := r.Header.Get("Authorization")
		if r.Method != "POST" || (auth != "" && !strings.HasPrefix(auth, "Bearer ")) {
			w.WriteHeader(401)
			return
		}
		key := strings.TrimPrefix(auth, "Bearer ")
		if key == "" && (r.URL.Path == "/api/tool-defaults" || r.URL.Path == "/api/poll" || r.URL.Path == "/api/pair") {
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10<<20))
		decoder.DisallowUnknownFields()
		out := json.NewEncoder(w)
		if r.URL.Path == "/api/tool-defaults" {
			h.mu.Lock()
			defer h.mu.Unlock()
			if !h.known(digest(key)) {
				w.WriteHeader(403)
				return
			}
			out.Encode(h.tools)
			return
		}
		if r.URL.Path == "/api/work" {
			h.workHTTP(w, r, decoder, key)
			return
		}
		if r.URL.Path == "/api/execution-report" {
			if key == "" {
				w.WriteHeader(401)
				return
			}
			h.receiveExecutions(w, decoder, key)
			return
		}
		if r.URL.Path == "/api/poll" {
			hash := digest(key)
			if !h.known(hash) {
				w.WriteHeader(403)
				return
			}
			var s State
			if decoder.Decode(&s) != nil || s.ID != hash[:16] {
				w.WriteHeader(400)
				return
			}
			s.Events = h.access.readEvents(s.ID, s.Events)
			h.mu.Lock()
			if !h.known(hash) {
				h.mu.Unlock()
				w.WriteHeader(403)
				return
			}
			m := h.machines[s.ID]
			if m != nil && m.State.Version > s.Version {
				h.mu.Unlock()
				w.WriteHeader(http.StatusConflict)
				return
			}
			if m == nil || m.State.Name != s.Name || m.State.Platform != s.Platform {
				if h.recordMachine(hash, s) != nil {
					h.mu.Unlock()
					w.WriteHeader(500)
					return
				}
			}
			if m == nil {
				m = &machine{hash: hash}
				h.machines[s.ID] = m
			}
			var refresh *board
			if h.records != nil {
				ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
				var err error
				refresh, err = h.records.catchUp(ctx, m, s)
				var fetch string
				if refresh == nil && err == nil {
					fetch, err = h.records.reconcile(ctx, m, s)
				}
				if refresh != nil {
					m.next = nil
					m.fetch = ""
				}
				cancel()
				if errors.Is(err, recordUnavailable) {
					h.mu.Unlock()
					w.WriteHeader(503)
					return
				}
				m.fetch = fetch
				m.RecordProblem = ""
				if err != nil {
					m.RecordProblem = err.Error()
					m.next = nil
				}
			}
			m.refreshing = refresh != nil
			s.PendingCheck = nil
			s.RecordPermit = ""
			s.Transfer = nil
			s.Evaluation = nil
			m.State = s
			m.seen = time.Now()
			if s.Busy != "" || (m.next != nil && (m.next.Version != s.Version || !h.pendingAllowed(m, s) || !h.grantCurrent(s, m.next))) {
				m.next = nil
			}
			if s.Busy == "" {
				m.cancel = false
				m.stopRef = ""
			}
			if s.Attempt != m.jump {
				m.jump = ""
			}
			reply := response{Scheduled: h.schedule != nil, Refresh: refresh, ReadExecutions: m.executionReads(), Jump: m.jump, Command: m.next, Cancel: m.cancel, StopRef: m.stopRef, Fetch: m.fetch}
			h.mu.Unlock()
			out.Encode(reply)
			return
		}
		if r.URL.Path == "/api/pair" {
			var payload struct{ Key string }
			if decoder.Decode(&payload) != nil || !hashPattern.MatchString(payload.Key) {
				w.WriteHeader(400)
				return
			}
			h.mu.Lock()
			defer h.mu.Unlock()
			if !equal(key, h.code) || !time.Now().Before(h.expires) || !h.pairActor.mayConfigure() || !h.access.current(h.pairActor) {
				w.WriteHeader(403)
				return
			}
			if h.organizations != nil {
				h.organizations.pair.Lock()
				defer h.organizations.pair.Unlock()
			}
			if h.registeredAnywhere(digest(payload.Key)) {
				w.WriteHeader(409)
				return
			}
			if h.access.record(h.pairActor, "Authorized machine pairing · "+digest(payload.Key)[:16]) != nil {
				accessError(w, accessFailure.Error())
				return
			}
			h.code = ""
			if h.register(digest(payload.Key)) != nil {
				w.WriteHeader(500)
				return
			}
			out.Encode(true)
			return
		}
		person := localAdmin
		if !equal(key, h.admin) {
			if auth != "" {
				w.WriteHeader(403)
				return
			}
			var ok bool
			person, ok = h.access.actor(r)
			if !ok {
				w.WriteHeader(401)
				return
			}
			if r.URL.Path != "/api/workspace" && r.Header.Get("X-Cude-User") != person.ID {
				w.WriteHeader(401)
				return
			}
		}
		if r.URL.Path == "/api/organizations" {
			h.organizationsHTTP(w, r, decoder, person, equal(key, h.admin))
			return
		}
		if r.URL.Path == "/api/mcp-access" {
			h.access.mcpAccess(w, person, decoder)
			return
		}
		if r.URL.Path == "/api/executions" {
			h.executions(w, r, decoder)
			return
		}
		h.workspaceAPI(w, r, decoder, person, "")
	})
}

// The browser and the MCP adapter use the same domain handlers and version checks.
// Only the verified server-side actor reaches this entry point.
func (h *hub) workspaceAPI(w http.ResponseWriter, r *http.Request, decoder *json.Decoder, person Actor, clientID string) {
	if !person.permitsRoute(r.URL.Path) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	out := json.NewEncoder(w)
	audit := func(text string) bool {
		if clientID != "" {
			if !h.access.workGrant(person, clientID) {
				w.WriteHeader(http.StatusForbidden)
				return false
			}
			text = "MCP · " + clientID + " · " + text
		}
		if h.access.record(person, text) != nil {
			accessError(w, accessFailure.Error())
			return false
		}
		return true
	}
	switch r.URL.Path {
	case "/api/operations":
		h.operationsHTTP(w, r, decoder, person)
	case "/api/jobs":
		h.jobsHTTP(w, r, decoder, person, audit)
	case "/api/records", "/api/metrics":
		h.history(w, r, decoder)
	case "/api/audit":
		h.access.auditHTTP(w, r, person, decoder)
	case "/api/settings":
		h.access.settings(w, r, person, decoder)
	case "/api/logout":
		h.access.signOut(w, r, person)
	case "/api/subscriptions":
		var p ToolPreferences
		if decoder.Decode(&p) != nil || !p.valid() {
			w.WriteHeader(400)
			return
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		if p.Version != h.tools.Version {
			w.WriteHeader(409)
			out.Encode(map[string]string{"Error": "Defaults changed. Review the latest provider settings."})
			return
		}
		if !audit("Requested subscription defaults update") {
			return
		}
		p.Version++
		if writePrivate(filepath.Join(h.dir, "tool-defaults.json"), []byte(encoded(p))) != nil {
			w.WriteHeader(500)
			return
		}
		h.tools = p
		if !audit("Updated subscription defaults") {
			return
		}
		out.Encode(p)
	case "/api/integrations":
		h.integrationsAPI(w, r, decoder, person)
	case "/api/revoke":
		var req struct{ Machine string }
		if decoder.Decode(&req) != nil {
			w.WriteHeader(400)
			return
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.machines[req.Machine] != nil && !audit("Requested machine revocation · "+req.Machine) {
			return
		}
		if err := h.revoke(req.Machine); err != nil {
			w.WriteHeader(409)
			out.Encode(map[string]string{"Error": err.Error()})
			return
		}
		if !audit("Revoked machine · " + req.Machine) {
			return
		}
		out.Encode(true)
	case "/api/agents":
		var change AgentChange
		if decoder.Decode(&change) != nil {
			w.WriteHeader(400)
			return
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		if !person.mayConfigure() && change.Op != "team" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if !audit("Requested agent catalog change") {
			return
		}
		if err := h.changeAgent(change); err != nil {
			w.WriteHeader(409)
			out.Encode(map[string]string{"Error": err.Error()})
			return
		}
		if !audit("Agent catalog · " + change.Op) {
			return
		}
		out.Encode(h.catalog)
	case "/api/workspace", "/api/list":
		h.mu.Lock()
		list := []machine{}
		var usage reservations
		if h.schedule != nil {
			usage = h.schedule.reservations()
		}
		for _, m := range h.machines {

			item := *m
			item.State.Scheduled = h.schedule != nil && m.State.Slots > 0
			if h.schedule != nil {
				item.State = h.schedule.policy.sessionView(person, item.State, usage)
			}
			item.Online = time.Since(m.seen) < 12*time.Second
			item.Pending = m.refreshing || m.next != nil || m.cancel || m.fetch != ""
			if h.records != nil {
				item.projectIndex()
				if m.RecordProblem != "" {
					item.State.Phase = "choose"
					item.State.Plan = nil
					item.State.Current = Project{}
					item.State.Tasks = nil
					item.State.Error = m.RecordProblem
				}
			}
			list = append(list, item)
		}
		tools := h.tools
		catalog := h.catalog
		h.mu.Unlock()
		if r.URL.Path == "/api/workspace" {
			for i := range list {
				prepareEvaluation(&list[i])
			}
			out.Encode(map[string]any{"Organizations": h.organizationMenu(person), "Viewer": person, "Activity": h.access.recent(), "ToolDefaults": tools, "Catalog": catalog, "Machines": list, "Downloads": h.downloads != ""})
		} else {
			out.Encode(list)
		}
	case "/api/code":
		h.mu.Lock()
		defer h.mu.Unlock()
		if !audit("Created a machine pairing code") {
			return
		}
		h.pairActor = person
		h.code = token(16)
		h.expires = time.Now().Add(5 * time.Minute)
		out.Encode(h.code)
	case "/api/action":
		if !h.storageHealthy(r.Context()) {
			w.WriteHeader(503)
			out.Encode(map[string]string{"Error": recordUnavailable.Error()})
			return
		}
		var a Action
		if decoder.Decode(&a) != nil || a.Heads != nil || (a.Manifest != "" && ((a.Op != "authorizeMerge" && a.Op != "decidePlan") || !hashPattern.MatchString(a.Manifest))) || a.RecordPermit != "" || a.AuditRef != "" || a.Comparison != nil || a.Merge != nil || a.Snapshot != nil ||
			(a.Checkout != nil && a.Op != "task") ||
			(a.DraftRevision != "" && ((a.Op != "accept" && a.Op != "reject") || !revisionID.MatchString(a.DraftRevision))) ||
			len(a.FeatureID) > 24 || (a.Draft != nil && a.Op != "saveFeature") || a.Op == "pipeline" || a.Sources != nil || len(a.ResourceKeys) > 500 || a.ResourceKeys != nil && a.Op != "connected" || a.Steps != nil || a.Workflow != nil || len(a.WorkflowID) > 48 || len(a.ModelID) > 128 || len(a.Text) > 2000 || len(a.Choice) > 20 || len(a.Criteria) > 1800 || len(a.Priority) > 5 || len(a.TaskID) > 24 || len(a.PlanID) > 24 || len(a.Op) > 16 {
			w.WriteHeader(400)
			return
		}
		if !person.permitsAction(a.Op) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if (gitSetting(a.Op) || a.Op == "knowledge" || a.Op == "authorizeMerge" || a.Op == "reviewHeads" || a.Op == "acceptance") && h.records == nil {
			w.WriteHeader(409)
			out.Encode(map[string]string{"Error": "Use the PostgreSQL-backed Hub to record approval decisions."})
			return
		}
		if a.Op != "approvePlan" && (a.PlanFiles != nil || a.PlanRevision != 0) {
			w.WriteHeader(400)
			return
		}
		if a.Op == "approvePlan" {
			if err := h.preparePlanFiles(r.Context(), &a); err != nil {
				w.WriteHeader(409)
				out.Encode(fields{"Error": err.Error()})
				return
			}
		}
		if !validCLIAction(a) || len(a.Recipient) > 180 || len(a.MessageID) > 64 || (a.Op != "askTask" && (a.Recipient != "" || a.MessageID != "")) {
			w.WriteHeader(400)
			return
		}
		if a.Op == "runChecks" {
			if err := h.prepareChecks(r.Context(), &a); err != nil {
				w.WriteHeader(409)
				out.Encode(map[string]string{"Error": err.Error()})
				return
			}
		} else if profileAction(a.Op) {
			if err := h.prepareProfile(r.Context(), &a); err != nil {
				w.WriteHeader(409)
				out.Encode(map[string]string{"Error": err.Error()})
				return
			}
		} else if a.Checkout != nil {
			if err := h.prepareCheckout(r.Context(), &a); err != nil {
				w.WriteHeader(409)
				out.Encode(map[string]string{"Error": err.Error()})
				return
			}
		} else if a.Op == "reviewHeads" || a.Op == "authorizeMerge" || a.Op == "checkMerge" || a.Op == "confirmFeature" {
			if err := h.checkMerge(r.Context(), &a); err != nil {
				w.WriteHeader(409)
				out.Encode(map[string]string{"Error": err.Error()})
				return
			}
		} else if a.Op == "approvePlan" || a.Op == "saveFeature" || a.Op == "connected" || a.Op == "planTasks" || a.Op == "task" || a.Op == "install" {
			h.integrations.mu.Lock()
			defer h.integrations.mu.Unlock()
			a.Sources = h.integrations.sources()
			a.grantGeneration = h.integrations.generation.Load()
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		m := h.machines[a.Machine]
		if m != nil && h.schedule != nil && h.schedule.gatePending(a, m.State) {
			w.WriteHeader(409)
			out.Encode(fields{"Error": "Resolve the latest quality job in Jobs before approving this change."})
			return
		}
		if m == nil || m.State.Version != a.Version || time.Since(m.seen) >= 12*time.Second || m.next != nil || !h.grantCurrent(m.State, &a) {
			w.WriteHeader(409)
			return
		}
		if m.refreshing || m.fetch != "" || m.RecordProblem != "" {
			w.WriteHeader(409)
			out.Encode(map[string]string{"Error": "Wait for project import or resolve the storage warning on this machine."})
			return
		}
		if (a.Op == "resolveBlock" || a.Op == "decidePlan" || a.Op == "planTasks" && a.FeatureID != "") && (h.schedule == nil || m.State.Slots < 1 || !m.State.SupportsPlanning) {
			w.WriteHeader(409)
			out.Encode(fields{"Error": "Use the scheduled Hub and matching 0.23 Runners for feature planning."})
			return
		}
		if h.records != nil && !m.State.SupportsDecisions && (featureAction(a.Op) || a.Op == "acceptance" || a.Op == "accept" || a.Op == "reject") {
			w.WriteHeader(409)
			out.Encode(map[string]string{"Error": "Update Cude Runner before changing review decisions."})
			return
		}
		if a.Op == "task" && h.records != nil && (!m.State.SupportsDependencies || m.State.Plan == nil || m.State.Plan.ID != a.PlanID) {
			w.WriteHeader(409)
			out.Encode(map[string]string{"Error": "Open the current project on an updated Runner first."})
			return
		}
		if !m.State.SupportsWorkflows && (a.Op == "install" || a.Op == "connected" || a.Op == "ready" || a.Op == "explore" || a.Op == "task" || a.Op == "planTasks") {
			w.WriteHeader(409)
			out.Encode(map[string]string{"Error": "Update Cude Runner before starting a project or workflow."})
			return
		}
		if a.Op == "archiveProject" && !m.State.SupportsFeatures {
			w.WriteHeader(409)
			out.Encode(map[string]string{"Error": "Update Cude Runner to verify project completion."})
			return
		}
		if a.Op == "verify" && a.ModelID != "" && person.Role != adminRole {
			var owner string
			if h.schedule != nil {
				_, c := h.schedule.policy.connection(m.State.ID, a.Choice)
				owner = c.Owner
			}
			if owner == "" || owner != person.ID {
				w.WriteHeader(403)
				out.Encode(fields{"Error": "Only an administrator or the assigned owner can test a model."})
				return
			}
		}
		if cliAction(a.Op) && !m.State.SupportsTools {
			w.WriteHeader(409)
			out.Encode(map[string]string{"Error": "Update Cude Runner to manage tools."})
			return
		}
		if a.Op == "connectCLI" && !m.State.InteractiveLogin {
			w.WriteHeader(409)
			out.Encode(map[string]string{"Error": "Enable interactive sign-in on this runner first."})
			return
		}
		a.AuditRef = h.access.reference(a.Machine, person)
		if a.Op == "stopChecks" && !m.State.Checking {
			w.WriteHeader(409)
			return
		}
		if a.Op == "stopChecks" || a.Op == "stopProjectJob" {
			if !m.State.SupportsProjectStatus || a.PlanID == "" || a.PlanID != m.State.BusyProjectID || a.PlanID != m.State.Current.ID || m.State.Busy == "" || m.cancel {
				w.WriteHeader(409)
				return
			}
			if !audit("Requested job stop · " + m.State.Name) {
				return
			}
			m.cancel = true
			m.stopRef = a.AuditRef
		} else if a.Op == "next" && m.State.Attempt == a.Choice && a.Choice != "" && m.State.Next != "" && m.State.Busy != "" {
			if !audit("Requested a model switch · " + m.State.Name) {
				return
			}
			m.jump = a.Choice
		} else if a.Op == "cancel" && m.State.Busy != "" {
			if !audit("Requested job stop · " + m.State.Name) {
				return
			}
			m.cancel = true
			m.stopRef = a.AuditRef
		} else if m.State.Busy == "" && a.Op != "cancel" {
			if !m.State.SupportsIntegrations {
				a.Sources = nil
			}
			if a.Op == "connected" {
				a.Sources = forProject(a.Sources, a.ResourceKeys)
			} else if m.State.Plan != nil && m.State.Plan.Kind == "connected" {
				a.Sources = forProject(a.Sources, m.State.Plan.ResourceKeys)
			}
			if a.Op == "saveFeature" && a.Draft != nil {
				keys := []string{}
				if w := a.Draft.Work; w != nil && w.Bug != nil && w.Bug.Repository != "" {
					keys = append(keys, w.Bug.Repository)
				}
				for _, ch := range a.Draft.Changes {
					keys = append(keys, ch.Repository)
				}
				a.Sources = forProject(a.Sources, keys)
			}
			if a.Op == "connected" && (len(a.Sources) == 0 || len(a.Sources) != len(a.ResourceKeys)) {
				w.WriteHeader(409)
				out.Encode(map[string]string{"Error": "Select fresh resources in Integrations and use a v0.5 or newer runner."})
				return
			}
			if a.Op == "saveFeature" {
				a.Text = person.Name
				a.Choice = ""
			}
			if h.records != nil && a.Op == "saveFeature" && m.State.SupportsDecisions {
				a.Choice = "managed"
			}
			if h.schedule != nil && m.State.Slots > 0 && queueOperation(a.Op) {
				if !audit("Scheduling - " + a.Op + " - " + m.State.Name) {
					return
				}
				if err := h.enqueue(r.Context(), m, a, person); err != nil {
					w.WriteHeader(409)
					out.Encode(map[string]string{"Error": err.Error()})
					return
				}
				out.Encode(true)
				return
			}
			if err := h.catalog.prepare(m.State, &a); err != nil {
				w.WriteHeader(409)
				out.Encode(map[string]string{"Error": err.Error()})
				return
			}
			if h.schedule != nil && !h.schedule.policy.permitsDirect(person.ID, m.State, a) {
				w.WriteHeader(403)
				out.Encode(fields{"Error": "This Runner session is paused, unlinked or assigned to another user."})
				return
			}
			if !audit("Requested " + actionLabel(a.Op) + " · " + m.State.Name) {
				return
			}
			if h.records != nil {
				ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
				err := h.records.authorize(ctx, m, &a, person)
				cancel()
				if err != nil {
					w.WriteHeader(http.StatusConflict)
					out.Encode(map[string]string{"Error": err.Error()})
					return
				}
			}
			m.nextActor, m.nextClient = person, clientID
			m.next = &a
		} else {
			w.WriteHeader(409)
			return
		}
		out.Encode(true)
	default:
		w.WriteHeader(404)
	}
}
