package relay

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
)

const defaultOrganization = "default"
const directoryContext = "cude organization directory v1"

var organizationID = regexp.MustCompile("^[a-f0-9]{24}$")
var directoryFailure = errors.New("Cannot open the organization directory. Check the Hub volume, database and identity keys together.")
var directoryConflict = errors.New("Choose a unique organization name of 1 to 80 characters.")

type organization struct{ ID, Name string }

func (o organization) prefix() string {
	if o.ID == defaultOrganization {
		return ""
	}
	return "/o/" + o.ID
}

type organizationEntry struct {
	organization
	hub     *hub
	handler http.Handler
}
type organizationDirectory struct {
	mu      sync.RWMutex
	pair    sync.Mutex
	root    *hub
	entries map[string]*organizationEntry
}

func (h *hub) openOrganizations(ctx context.Context) error {
	d := &organizationDirectory{root: h, entries: make(map[string]*organizationEntry)}
	h.orgID, h.organizations = defaultOrganization, d
	home := organization{defaultOrganization, "My organization"}
	d.entries[home.ID] = &organizationEntry{home, h, h.organizationHandler()}
	saved, err := d.read(ctx)
	if err != nil {
		return directoryFailure
	}
	for _, o := range saved {
		if !validOrganizationName(o.Name) {
			return directoryFailure
		}
		if o.ID == defaultOrganization {
			d.entries[o.ID].Name = o.Name
			continue
		}
		if !organizationID.MatchString(o.ID) || d.entries[o.ID] != nil {
			return directoryFailure
		}
		e, err := d.open(ctx, o, false)
		if err != nil {
			return directoryFailure
		}
		d.entries[o.ID] = e
	}
	return nil
}
func validOrganizationName(name string) bool {
	return name == strings.TrimSpace(name) && validText(name, 80) && strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Cf) }) < 0
}
func (d *organizationDirectory) key(id string) string {
	if id == defaultOrganization {
		return d.root.records.org
	}
	return digest(encoded([]string{d.root.records.org, id}))
}
func (d *organizationDirectory) read(ctx context.Context) ([]organization, error) {
	h := d.root
	var items []organization
	file := filepath.Join(h.dir, "organizations.bin")
	if h.records == nil {
		b, err := readProtected(file)
		if os.IsNotExist(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		plain, err := h.access.aead.Open(nil, nil, b, []byte(directoryContext))
		if err != nil || json.Unmarshal(plain, &items) != nil {
			return nil, directoryFailure
		}
		return items, nil
	}
	if _, err := os.Lstat(file); !os.IsNotExist(err) {
		return nil, directoryFailure
	}
	rows, err := h.records.db.QueryContext(ctx, "SELECT organization,descriptor FROM cude_organizations WHERE installation=$1 AND descriptor IS NOT NULL", h.records.org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var b []byte
		var o organization
		if rows.Scan(&id, &b) != nil {
			return nil, directoryFailure
		}
		plain, err := h.access.aead.Open(nil, nil, b, []byte(directoryContext+"/"+id))
		if err != nil || json.Unmarshal(plain, &o) != nil || id != d.key(o.ID) {
			return nil, directoryFailure
		}
		items = append(items, o)
	}
	return items, rows.Err()
}
func (d *organizationDirectory) save(ctx context.Context, o organization, create bool) error {
	h := d.root
	if h.records == nil {
		items := []organization{o}
		for _, e := range d.entries {
			if e.ID != o.ID {
				items = append(items, e.organization)
			}
		}
		b := h.access.aead.Seal(nil, nil, []byte(encoded(items)), []byte(directoryContext))
		return writePrivate(filepath.Join(h.dir, "organizations.bin"), b)
	}
	id := d.key(o.ID)
	b := h.access.aead.Seal(nil, nil, []byte(encoded(o)), []byte(directoryContext+"/"+id))
	query := "UPDATE cude_organizations SET descriptor=$3 WHERE organization=$1 AND installation=$2"
	if create {
		query = "INSERT INTO cude_organizations (organization,installation,descriptor) VALUES ($1,$2,$3)"
	}
	res, err := h.records.db.ExecContext(ctx, query, id, h.records.org, b)
	if err != nil {
		return directoryFailure
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return directoryFailure
	}
	return nil
}

// Each organization owns a separate machine registry, key material, catalog,
// integration store, access store, bot bindings, job index and scheduler.
func (d *organizationDirectory) open(ctx context.Context, o organization, create bool) (*organizationEntry, error) {
	base := filepath.Join(d.root.dir, "organizations")
	dir := filepath.Join(base, o.ID)
	if create {
		if _, err := privateRoot(d.root.dir, "organizations"); err != nil {
			return nil, err
		}
		if err := os.Mkdir(dir, 0700); err != nil {
			return nil, err
		}
		if err := os.Mkdir(filepath.Join(dir, "registry"), 0700); err != nil {
			return nil, err
		}
	}
	if !privateDirectory(base) || !privateDirectory(dir) || !privateDirectory(filepath.Join(dir, "registry")) {
		return nil, directoryFailure
	}
	// Refuse to reinitialize a lost identity key or trust a swapped directory.
	marker := filepath.Join(dir, "binding")
	if !create {
		if _, err := os.Stat(filepath.Join(dir, "identity.key")); err != nil {
			return nil, directoryFailure
		}
	}
	child := newHub(dir)
	if child.catalogErr != nil {
		return nil, child.catalogErr
	}
	aad := []byte(directoryContext + "/" + o.ID)
	if create {
		if err := writePrivate(marker, child.access.aead.Seal(nil, nil, nil, aad)); err != nil {
			return nil, err
		}
	} else {
		b, err := readProtected(marker)
		if err != nil {
			return nil, err
		}
		if _, err = child.access.aead.Open(nil, nil, b, aad); err != nil {
			return nil, err
		}
	}
	child.orgID, child.organizations = o.ID, d
	child.admin, child.downloads = d.root.admin, d.root.downloads
	child.access.origin = d.root.access.origin
	child.access.prefix = o.prefix()
	child.integrations.prefix = o.prefix()
	child.integrations.configure(child.access.origin)
	if s := d.root.records; s != nil {
		child.records = &recordStore{db: s.db, org: d.key(o.ID), key: child.access.aead}
		if err := child.records.restore(ctx, child); err != nil {
			return nil, err
		}
		if err := child.loadSchedule(ctx, child.records); err != nil {
			return nil, err
		}
	}
	return &organizationEntry{o, child, child.organizationHandler()}, nil
}
func (d *organizationDirectory) lookup(id string) *organizationEntry {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.entries[id]
}
func (d *organizationDirectory) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if strings.Contains(path, "\\") || strings.Contains(path, "//") || strings.Contains(path+"/", "/./") || strings.Contains(path+"/", "/../") || r.URL.RawPath != "" {
		http.NotFound(w, r)
		return
	}
	if !strings.HasPrefix(path, "/o/") {
		d.entriesHandler(defaultOrganization, w, r)
		return
	}
	id, rest, ok := strings.Cut(strings.TrimPrefix(path, "/o/"), "/")
	if !organizationID.MatchString(id) || !ok {
		http.NotFound(w, r)
		return
	}
	scoped := r.Clone(r.Context())
	scoped.URL.Path = "/" + rest
	d.entriesHandler(id, w, scoped)
}
func (d *organizationDirectory) entriesHandler(id string, w http.ResponseWriter, r *http.Request) {
	e := d.lookup(id)
	if e == nil {
		http.NotFound(w, r)
		return
	}
	e.handler.ServeHTTP(w, r)
}
func (h *hub) registeredAnywhere(hash string) bool {
	d := h.organizations
	if d == nil {
		return h.known(hash) || h.revoked(hash)
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	for _, e := range d.entries {
		if e.hub.known(hash) || e.hub.revoked(hash) {
			return true
		}
	}
	return false
}

type membership struct{ ID, Name, Role string }
type organizationMenu struct {
	Current string
	Owner   bool
	Choices []membership
}

// OIDC IDs already digest the verified issuer and subject. Email, organization
// name and the role at the source never establish membership elsewhere.
func (a *accessStore) membership(person Actor) string {
	if person == localAdmin {
		return adminRole
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if person.Method != "OIDC" || !a.data.Config.Enabled {
		return ""
	}
	for _, u := range a.data.Users {
		if u.ID == person.ID && !u.Disabled {
			return u.Role
		}
	}
	return ""
}
func (h *hub) organizationMenu(person Actor) *organizationMenu {
	d := h.organizations
	if d == nil {
		return nil
	}
	v := &organizationMenu{Current: h.orgID, Owner: person == localAdmin}
	d.mu.RLock()
	defer d.mu.RUnlock()
	for _, e := range d.entries {
		if role := e.hub.access.membership(person); role != "" {
			v.Choices = append(v.Choices, membership{e.ID, e.Name, role})
		}
	}
	slices.SortFunc(v.Choices, func(a, b membership) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return v
}
func (d *organizationDirectory) change(ctx context.Context, id, name string, create bool) (organization, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	name = strings.TrimSpace(name)
	if !validOrganizationName(name) {
		return organization{}, directoryConflict
	}
	for _, e := range d.entries {
		if (create || e.ID != id) && strings.EqualFold(name, e.Name) {
			return organization{}, directoryConflict
		}
	}
	o := organization{id, name}
	var e *organizationEntry
	if create {
		o.ID = token(12)
		var err error
		e, err = d.open(ctx, o, true)
		if err != nil {
			return organization{}, directoryFailure
		}
	} else {
		current := d.entries[id]
		if current == nil {
			return organization{}, directoryFailure
		}
		e = &organizationEntry{o, current.hub, current.handler}
	}
	event := "Renamed organization"
	if create {
		event = "Created organization"
	}
	if e.hub.access.record(localAdmin, event+" · "+name) != nil || d.save(ctx, o, create) != nil {
		return organization{}, directoryFailure
	}
	d.entries[o.ID] = e
	return o, nil
}
func (h *hub) organizationsHTTP(w http.ResponseWriter, r *http.Request, dec *json.Decoder, person Actor, owner bool) {
	d := h.organizations
	if d == nil {
		http.NotFound(w, r)
		return
	}
	var p struct{ Op, ID, Name string }
	if dec.Decode(&p) != nil {
		w.WriteHeader(400)
		return
	}
	out := json.NewEncoder(w)
	switch p.Op {
	case "list":
		out.Encode(h.organizationMenu(person))
	case "create", "rename":
		if !owner || person != localAdmin {
			w.WriteHeader(403)
			return
		}
		if p.ID != "" && (p.Op == "create" || p.ID != h.orgID) {
			w.WriteHeader(400)
			return
		}
		o, err := d.change(r.Context(), h.orgID, p.Name, p.Op == "create")
		if err != nil {
			accessError(w, err.Error())
			return
		}
		out.Encode(fields{"ID": o.ID, "Path": o.prefix() + "/"})
	case "switch":
		e := d.lookup(p.ID)
		if e == nil || e.hub.access.membership(person) == "" {
			w.WriteHeader(403)
			return
		}
		path := e.prefix() + "/"
		// Each target authenticates its own session. An active membership does
		// not grant a reusable browser session or bypass the target's SSO policy.
		if !owner {
			if current, ok := e.hub.access.actor(r); !ok || current.ID != person.ID {
				path += "auth/oidc/login"
			}
		}
		out.Encode(fields{"ID": e.ID, "Path": path})
	default:
		w.WriteHeader(400)
	}
}
func validHubURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.RawPath != "" || u.ForceQuery || strings.ContainsAny(raw, "?#") {
		return false
	}
	if u.Path == "" {
		return validURL(raw)
	}
	return strings.HasPrefix(u.Path, "/o/") && organizationID.MatchString(strings.TrimPrefix(u.Path, "/o/")) && validURL(strings.TrimSuffix(raw, u.Path))
}
func bindRunnerOrganization(dir, base string) error {
	u, err := url.Parse(base)
	if err != nil {
		return err
	}
	scope := "default"
	if u.Path != "" {
		scope = digest(base)
	}
	marker := filepath.Join(dir, "runner.organization")
	old, err := os.ReadFile(marker)
	blocked := errors.New("Use a fresh dedicated Runner data directory for each organization.")
	if err == nil {
		if string(old) != scope {
			return blocked
		}
		return nil
	}
	if !os.IsNotExist(err) {
		return blocked
	}
	if u.Path != "" {
		files, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, f := range files {
			switch f.Name() {
			case "registry", "jobs", "projects":
				nested, err := os.ReadDir(filepath.Join(dir, f.Name()))
				if err != nil || len(nested) != 0 {
					return blocked
				}
			case "runner.lock":
			default:
				return blocked
			}
		}
	}
	return writePrivate(marker, []byte(scope))
}
