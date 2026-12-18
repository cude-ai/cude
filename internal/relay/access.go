package relay

import (
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	adminRole     = "Admin"
	memberRole    = "Member"
	sessionCookie = "cude_sso"
	loginCookie   = "cude_login"
	accessContext = "cude identity store v1"
)

var localAdmin = Actor{ID: "local", Name: "Local administrator", Method: "Local", Role: adminRole}
var accessFailure = errors.New("Cannot open or save organization access. Check the hub data directory and identity key.")

type Actor struct {
	ID, Name, Email, Method, Role string
	AccessRevision                uint64 `json:",omitempty"`
}
type userRecord struct {
	Actor
	Disabled  bool
	LastLogin time.Time
}
type invitation struct {
	ID, Email, Role, Status string
	Created, Expires        time.Time
}
type loginConfig struct {
	Issuer, ClientID, Secret string
	Enabled                  bool
}
type accessFile struct {
	Chain       *auditChain `json:",omitempty"`
	MCP         []mcpGrant  `json:",omitempty"`
	Version     uint64
	Config      loginConfig
	Users       []userRecord
	Invitations []invitation
	Events      []Event
}
type browserSession struct {
	ID    string
	Until time.Time
}
type accessStore struct {
	fileDigest          string
	mu                  sync.Mutex
	dir, origin, prefix string
	aead                cipher.AEAD
	data                accessFile
	loginEpoch          uint64
	sessions            map[string]browserSession
	pending             map[string]loginAttempt
	client              *http.Client
}

func openAccess(dir string) (*accessStore, error) {
	a := &accessStore{dir: dir, origin: "http://127.0.0.1:7341", sessions: make(map[string]browserSession), pending: make(map[string]loginAttempt), data: accessFile{Version: 1}, client: &http.Client{Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	raw, err := readProtected(filepath.Join(dir, "identity.bin"))
	aead, e := privateCipher(filepath.Join(dir, "identity.key"), os.IsNotExist(err))
	if e != nil {
		return nil, accessFailure
	}
	a.aead = aead
	if os.IsNotExist(err) {
		return a, nil
	}
	if err != nil {
		return nil, accessFailure
	}
	b, e := a.aead.Open(nil, nil, raw, []byte(accessContext))
	if e != nil || json.Unmarshal(b, &a.data) != nil || a.data.Version == 0 {
		return nil, accessFailure
	}
	if valid, _ := a.data.Chain.verify(a.data.Events, ""); !valid {
		return nil, accessFailure
	}
	a.fileDigest = digest(string(raw))
	return a, nil
}
func (a *accessStore) configure(origin string) {
	if override := os.Getenv("CUDE_PUBLIC_URL"); override != "" {
		origin = override
	}
	a.origin = strings.TrimSuffix(origin, "/")
}
func (a *accessStore) redirect() string { return a.origin + a.prefix + "/auth/oidc/callback" }
func (a *accessStore) sessionName() string {
	if a.prefix == "" {
		return sessionCookie
	}
	return sessionCookie + "_" + strings.TrimPrefix(a.prefix, "/o/")
}
func (a *accessStore) commit(next accessFile, actor Actor, text string) error {
	if !a.unchanged() {
		return accessFailure
	}
	next.appendEvent(Event{Text: auditLabel(text), At: time.Now().UTC().Format(time.RFC3339Nano), Actor: &actor})
	blob := a.aead.Seal(nil, nil, []byte(encoded(next)), []byte(accessContext))
	if writePrivate(filepath.Join(a.dir, "identity.bin"), blob) != nil {
		return accessFailure
	}
	a.fileDigest = digest(string(blob))
	a.data = next
	return nil
}
func (a *accessStore) record(actor Actor, text string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.currentLocked(actor) {
		return accessFailure
	}
	return a.commit(a.data, actor, text)
}

// Only an opaque, machine-bound reference travels with commands. Runners cannot supply identity fields.
func (a *accessStore) reference(machine string, actor Actor) string {
	return base64.RawURLEncoding.EncodeToString(a.aead.Seal(nil, nil, []byte(encoded(actor)), []byte("cude activity v1/"+machine)))
}
func (a *accessStore) readEvents(id string, source []Event) []Event {
	result := slices.Clone(source)
	for i, e := range result {
		result[i].Actor = nil
		result[i].AuditRef = ""
		if e.AuditRef == "" && e.System {
			result[i].Actor = &Actor{ID: "system", Name: "System", Method: "System"}
		}
		result[i].System = false
		if e.AuditRef == "" || len(e.AuditRef) > 4096 {
			continue
		}
		raw, err := base64.RawURLEncoding.DecodeString(e.AuditRef)
		if err != nil {
			continue
		}
		b, err := a.aead.Open(nil, nil, raw, []byte("cude activity v1/"+id))
		var person Actor
		if err == nil && json.Unmarshal(b, &person) == nil {
			result[i].Actor = &person
		}
	}
	return result
}
func (a *accessStore) recent() []Event {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.data.Events[:min(100, len(a.data.Events))]
}
func (a *accessStore) actor(r *http.Request) (Actor, bool) {
	cookie, err := singleCookie(r, a.sessionName())
	if err != nil || r.Header.Get("X-Cude-Request") != "workspace" || r.Header.Get("Origin") != a.origin {
		return Actor{}, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.sessions[digest(cookie.Value)]
	if !ok || !a.data.Config.Enabled || !time.Now().Before(s.Until) {
		return Actor{}, false
	}
	for _, u := range a.data.Users {
		if u.ID == s.ID && !u.Disabled {
			return u.Actor, true
		}
	}
	return Actor{}, false
}
func (a *accessStore) expire(id string) {
	for k, s := range a.sessions {
		if s.ID == id || !time.Now().Before(s.Until) {
			delete(a.sessions, k)
		}
	}
}
func normalizeEmail(raw string) string {
	address := strings.ToLower(strings.TrimSpace(raw))
	e, err := mail.ParseAddress(address)
	if err != nil || e.Address != address || len(address) > 254 || strings.ContainsAny(address, " \t\r\n") {
		return ""
	}
	return address
}
func personName(name, email string) string {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 160 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return email
	}
	return name
}
func pendingInvite(v invitation) bool { return v.Status == "Pending" && v.Expires.After(time.Now()) }

type accessRequest struct {
	Op, Panel, ID, Email, Role, Issuer, ClientID, Secret string
	Enabled                                              bool
	Version                                              uint64
}

func (a *accessStore) view(panel string) map[string]any {
	cfg := a.data.Config
	out := map[string]any{"Version": a.data.Version, "LoginURL": a.origin + a.prefix + "/auth/oidc/login", "Enabled": cfg.Enabled}
	switch panel {
	case "sso":
		out["Issuer"], out["ClientID"], out["HasSecret"], out["Callback"] = cfg.Issuer, cfg.ClientID, cfg.Secret != "", a.redirect()
	case "users":
		out["Users"] = a.data.Users
	case "invitations":
		invites := slices.Clone(a.data.Invitations)
		for i, v := range invites {
			if v.Status == "Pending" && !pendingInvite(v) {
				invites[i].Status = "Expired"
			}
		}
		out["Invitations"] = invites
	}
	return out
}
func accessError(w http.ResponseWriter, msg string) {
	w.WriteHeader(http.StatusConflict)
	json.NewEncoder(w).Encode(map[string]string{"Error": msg})
}
func (a *accessStore) settings(w http.ResponseWriter, r *http.Request, actor Actor, d *json.Decoder) {
	if actor.Role != adminRole {
		w.WriteHeader(403)
		return
	}
	var p accessRequest
	if d.Decode(&p) != nil || !slices.Contains([]string{"sso", "users", "invitations"}, p.Panel) {
		w.WriteHeader(400)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.currentLocked(actor) {
		w.WriteHeader(403)
		return
	}
	if p.Op == "list" {
		json.NewEncoder(w).Encode(a.view(p.Panel))
		return
	}
	if p.Version != a.data.Version {
		accessError(w, "Access settings changed. Refresh this page before trying again.")
		return
	}
	next := a.data
	var changedID string
	reset := false
	text := ""
	switch p.Op {
	case "save":
		prev := next.Config
		cfg := loginConfig{Issuer: strings.TrimSpace(p.Issuer), ClientID: strings.TrimSpace(p.ClientID), Secret: p.Secret, Enabled: p.Enabled}
		if cfg.Secret == "" && cfg.Issuer == prev.Issuer && cfg.ClientID == prev.ClientID {
			cfg.Secret = prev.Secret
		}
		if !validIssuer(cfg.Issuer) || cfg.ClientID == "" || len(cfg.ClientID) > 512 || strings.TrimSpace(cfg.Secret) == "" || len(cfg.Secret) > 4096 || !validOrigin(a.origin) {
			accessError(w, "Use an HTTPS issuer, a client ID and a client secret. Enter the secret again when changing the issuer or client ID. Check the public hub URL.")
			return
		}
		if cfg.Issuer != prev.Issuer && prev.Issuer != "" && len(next.Users) > 0 {
			accessError(w, "This issuer is linked to existing users. Keep the current issuer to preserve their identities.")
			return
		}
		if cfg.Enabled {
			a.mu.Unlock()
			_, _, err := a.discover(r.Context(), cfg)
			a.mu.Lock()
			if err != nil {
				accessError(w, "Could not verify the provider. Check its issuer URL, discovery document and HTTPS endpoints.")
				return
			}
			if a.data.Version != p.Version {
				accessError(w, "Settings changed during discovery. Refresh and try again.")
				return
			}
			next = a.data
		}
		next.Config = cfg
		text = "Updated Single Sign On"
		if prev != cfg {
			reset = true
		}
	case "invite":
		email := normalizeEmail(p.Email)
		if email == "" || (p.Role != adminRole && p.Role != memberRole) {
			accessError(w, "Enter a valid email address and role.")
			return
		}
		for _, u := range next.Users {
			if u.Email == email {
				accessError(w, "This account is already in Users.")
				return
			}
		}
		for _, v := range next.Invitations {
			if v.Email == email && pendingInvite(v) {
				accessError(w, "A pending invitation already exists for this address.")
				return
			}
		}
		if len(next.Invitations) >= 5000 {
			accessError(w, "The invitation limit was reached.")
			return
		}
		now := time.Now().UTC()
		next.Invitations = append([]invitation{{ID: token(16), Email: email, Role: p.Role, Status: "Pending", Created: now, Expires: now.Add(7 * 24 * time.Hour)}}, next.Invitations...)
		text = "Invited " + email + " as " + p.Role
	case "revoke", "renew":
		next.Invitations = slices.Clone(next.Invitations)
		for i, v := range next.Invitations {
			if v.ID != p.ID || v.Status != "Pending" {
				continue
			}
			if p.Op == "revoke" && pendingInvite(v) {
				next.Invitations[i].Status = "Revoked"
				text = "Revoked invitation for " + v.Email
			}
			if p.Op == "renew" && !pendingInvite(v) {
				for _, other := range next.Invitations {
					if other.Email == v.Email && pendingInvite(other) {
						accessError(w, "A pending invitation already exists for this address.")
						return
					}
				}
				for _, u := range next.Users {
					if u.Email == v.Email {
						accessError(w, "This account is already in Users.")
						return
					}
				}
				next.Invitations[i].Expires = time.Now().UTC().Add(7 * 24 * time.Hour)
				text = "Renewed invitation for " + v.Email
			}
		}
	case "disable", "enable", "role", "signOutAll":
		next.Users = slices.Clone(next.Users)
		for i, u := range next.Users {
			if u.ID != p.ID || u.ID == actor.ID {
				continue
			}
			if p.Op == "signOutAll" && !u.Disabled {
				text = "Revoked sessions and MCP tokens for " + u.Email
			}
			if p.Op == "disable" && !u.Disabled {
				next.Users[i].Disabled = true
				text = "Suspended " + u.Email
			}
			if p.Op == "enable" && u.Disabled {
				next.Users[i].Disabled = false
				text = "Restored access for " + u.Email
			}
			if p.Op == "role" && u.Role != p.Role && (p.Role == adminRole || p.Role == memberRole) {
				next.Users[i].Role = p.Role
				text = "Changed role for " + u.Email + " to " + p.Role
			}
			changedID = u.ID
		}
	}
	if text == "" {
		accessError(w, "The requested change is unavailable. Check the current access list.")
		return
	}
	if reset || changedID != "" {
		next.Users = slices.Clone(next.Users)
		for i, u := range next.Users {
			if reset || u.ID == changedID {
				next.Users[i].AccessRevision++
			}
		}
		next.MCP = slices.DeleteFunc(slices.Clone(next.MCP), func(g mcpGrant) bool { return g.Owner == changedID || reset && g.Owner != localAdmin.ID })
	}
	next.Version++
	if a.commit(next, actor, text) != nil {
		accessError(w, accessFailure.Error())
		return
	}
	if reset || changedID != "" {
		a.loginEpoch++
		clear(a.pending)
	}
	if reset {
		clear(a.sessions)
	}
	if changedID != "" {
		a.expire(changedID)
	}
	json.NewEncoder(w).Encode(a.view(p.Panel))
}

var actionLabels = map[string]string{
	"branching": "a Git branching strategy change", "mergeAuthority": "a planned Git merge authority change",
	"runChecks": "a verification run", "scanProfile": "a verification profile scan", "saveProfile": "a verification policy revision",
	"knowledge": "a project knowledge revision", "acceptance": "an acceptance policy change", "reviewHeads": "a review of request revisions", "authorizeMerge": "a revision-bound merge authorization",
	"verification": "a merge verification policy change", "saveFeature": "a feature scope change", "checkMerge": "a merge check", "confirmFeature": "feature acceptance",
	"archiveProject": "project archive", "cancelProject": "project cancellation",
	"reopenProject": "project reopening", "restoreProject": "project restoration",
	"askTask": "an agent reply", "task": "a task run", "planTasks": "a planning request", "decidePlan": "a planning decision", "resolveBlock": "a human response",
	"ready": "a starter", "connected": "project setup", "new": "a new project",
	"open": "a project switch", "install": "project installation", "explore": "discovery",
	"accept": "draft approval", "reject": "changes", "installCLI": "CLI installation",
	"updateCLI": "a CLI update", "removeCLI": "CLI removal", "connectCLI": "CLI sign-in",
	"add": "a new task", "edit": "a task edit", "verify": "verification", "refresh": "a refresh",
	"recommend": "a recommendation", "setWorkflow": "a workflow change",
	"idea": "acceptance of a suggestion", "dismiss": "dismissal of a suggestion", "back": "proposal removal",
}

func actionLabel(op string) string {
	if text := actionLabels[op]; text != "" {
		return text
	}
	return "a runner action"
}
