package relay

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Each self-hosted hub represents exactly one organization.
type selection struct {
	Org             string
	Resources       []Resource
	Selected        []string
	Partial, Failed bool
	Checked         time.Time
}
type connection struct {
	selection
	Auth      credentials
	Config    string
	FigmaKeys map[string]string `json:",omitempty"`
}
type providerView struct {
	selection
	Provider, Callback, Scope string
	Connected, Stale          bool
	Missing                   []string
}
type book struct {
	Binding     []byte `json:",omitempty"`
	Version     uint64
	Connections map[string]connection
}
type integrationStore struct {
	// Set only while handling an administrator mutation under mu.
	guard      func() bool
	prefix     string
	bots       *botStore
	access     *accessStore
	generation atomic.Uint64
	mu         sync.Mutex
	dir        string
	data       book
	settings   map[string]providerConfig
	client     *http.Client
	pending    map[string]oauthRequest
}
type integrationRequest struct {
	Op, Provider, Org   string
	FileKey, ResourceID string
	Version             uint64
	Selected            []string
}
type integrationView struct {
	Version   uint64
	Providers []providerView
	URL       string
}
type oauthRequest struct {
	Session                      string
	Person                       Actor
	State, Cookie, Verifier, Org string
	Version                      uint64
	Expires                      time.Time
}

// The authenticated context is part of the persisted v1 format. Keep it stable across product renames.
const integrationStoreContext = "Devrelay integrations 1"

var storageFailure = errors.New("Could not open or save the encrypted integration store. Check the hub data directory and key.")
var changed = errors.New("Integration settings changed. Reload the connections and review your changes.")

func (b *integrationStore) configure(origin string) {
	if override := os.Getenv("CUDE_PUBLIC_URL"); override != "" {
		origin = strings.TrimSuffix(override, "/")
	}
	for _, p := range providers {
		b.settings[p] = organizationConfig(p, origin, b.prefix)
	}
}
func (b *integrationStore) aead(create bool) (cipher.AEAD, error) {
	return privateCipher(filepath.Join(b.dir, "integrations.key"), create)
}
func privateCipher(path string, create bool) (cipher.AEAD, error) {
	raw, e := readProtected(path)
	if create && os.IsNotExist(e) {
		raw = make([]byte, 32)
		rand.Read(raw)
		e = writePrivate(path, raw)
	}
	if e != nil || len(raw) != 32 {
		return nil, storageFailure
	}
	block, e := aes.NewCipher(raw)
	if e != nil {
		return nil, storageFailure
	}
	return cipher.NewGCMWithRandomNonce(block)
}
func loadIntegrations(dir string) (*integrationStore, error) {
	b := &integrationStore{dir: dir, settings: map[string]providerConfig{}, client: &http.Client{Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, pending: map[string]oauthRequest{}, data: book{Version: 1, Connections: map[string]connection{}}}
	b.configure("http://127.0.0.1:7341")
	raw, e := readProtected(filepath.Join(dir, "integrations.bin"))
	if os.IsNotExist(e) {
		return b, nil
	}
	a, err := b.aead(false)
	if err != nil || e != nil {
		return nil, storageFailure
	}
	plain, err := a.Open(nil, nil, raw, []byte(integrationStoreContext))
	if err != nil || json.Unmarshal(plain, &b.data) != nil || b.data.Connections == nil {
		return nil, storageFailure
	}
	return b, nil
}
func (b *integrationStore) validBinding() bool {
	if len(b.data.Binding) == 0 {
		return true
	}
	_, err := b.access.aead.Open(nil, nil, b.data.Binding, []byte("cude workspace integrations v1"))
	return err == nil
}

func (b *integrationStore) save(next book) error {
	if b.guard != nil && !b.guard() {
		return accessFailure
	}
	if b.access != nil && len(next.Binding) == 0 {
		next.Binding = b.access.aead.Seal(nil, nil, nil, []byte("cude workspace integrations v1"))
	}
	_, e := os.Stat(filepath.Join(b.dir, "integrations.bin"))
	a, err := b.aead(os.IsNotExist(e))
	if err != nil {
		return storageFailure
	}
	raw := a.Seal(nil, nil, []byte(encoded(next)), []byte(integrationStoreContext))
	if writePrivate(filepath.Join(b.dir, "integrations.bin"), raw) != nil {
		return storageFailure
	}
	b.generation.Add(1)
	b.data = next
	return nil
}
func (b *integrationStore) put(p string, x connection, invalidate bool) error {
	d := b.data
	d.Connections = map[string]connection{}
	for k, v := range b.data.Connections {
		if k != p {
			d.Connections[k] = v
		}
	}
	if x.Auth.Access != "" {
		d.Connections[p] = x
	}
	if invalidate {
		d.Version++
	}
	if err := b.save(d); err != nil {
		return err
	}
	if invalidate && b.bots != nil {
		b.bots.drop(func(k botScope) bool { return strings.HasPrefix(k.Repository, p+":") })
	}
	return nil
}
func (b *integrationStore) stale(p string, x connection) bool {
	c := b.settings[p]
	return x.Failed || len(c.missing) > 0 || x.Config != c.fingerprint() || time.Since(x.Checked) > 24*time.Hour || (!x.Auth.Until.IsZero() && time.Now().After(x.Auth.Until) && x.Auth.Refresh == "" && p != "infisical")
}
func (b *integrationStore) view() integrationView {
	v := integrationView{Version: b.data.Version}
	for _, p := range providers {
		c := b.settings[p]
		x, ok := b.data.Connections[p]
		v.Providers = append(v.Providers, providerView{x.selection, p, c.redirect, c.scope, ok, ok && b.stale(p, x), c.missing})
	}
	return v
}
func (b *integrationStore) renew(ctx context.Context, p string, x connection) (connection, error) {
	if x.Config != b.settings[p].fingerprint() || len(b.settings[p].missing) > 0 {
		return x, invalidConnection
	}
	if !x.Auth.Until.IsZero() && time.Until(x.Auth.Until) < time.Minute {
		if x.Auth.Refresh == "" && p != "infisical" {
			return x, invalidConnection
		}
		auth, e := b.exchange(ctx, p, "", "", x.Auth.Refresh)
		if e != nil {
			return x, e
		}
		x.Auth = auth
		if e = b.put(p, x, false); e != nil {
			return x, e
		}
	}
	return x, nil
}
func (b *integrationStore) syncResources(ctx context.Context, p string, x connection, fresh bool) error {
	var err error
	if !fresh {
		x, err = b.renew(ctx, p, x)
	}
	var rows []Resource
	var partial bool
	if err == nil {
		rows, partial, err = b.discover(ctx, p, x)
	}
	if err != nil {
		if !fresh {
			x.Failed = true
			if e := b.put(p, x, true); e != nil {
				return e
			}
		}
		return err
	}
	keep := []string{}
	for _, r := range rows {
		if slices.Contains(x.Selected, r.ID) && slices.Contains(x.Resources, r) {
			keep = append(keep, r.ID)
		}
	}
	x.Resources = rows
	x.Selected = keep
	x.Partial = partial
	x.Failed = false
	x.Checked = time.Now().UTC()
	return b.put(p, x, true)
}
func (b *integrationStore) connect(ctx context.Context, w http.ResponseWriter, r *http.Request, q integrationRequest, person Actor) (string, error) {
	p := q.Provider
	c := b.settings[p]
	if len(c.missing) > 0 {
		return "", invalidConnection
	}
	if p != "azure" {
		q.Org = ""
	}
	if p == "azure" && !domain.MatchString(q.Org) {
		return "", errors.New("Enter an Azure DevOps organization name, without the URL.")
	}
	if p == "infisical" {
		auth, err := b.exchange(ctx, p, "", "", "")
		if err != nil {
			return "", err
		}
		return "", b.syncResources(ctx, p, connection{Auth: auth, Config: c.fingerprint()}, true)
	}
	if origin := r.Header.Get("Origin"); origin != "" && c.redirect != origin+b.prefix+"/oauth/"+p+"/callback" {
		return "", errors.New("Open the dashboard on the registered callback origin before connecting.")
	}
	flow := oauthRequest{Person: person, State: token(32), Cookie: token(32), Verifier: token(32), Org: q.Org, Version: b.data.Version, Expires: time.Now().Add(10 * time.Minute)}
	if person.Method == "OIDC" {
		session, err := singleCookie(r, b.access.sessionName())
		if err != nil {
			return "", accessFailure
		}
		flow.Session = digest(session.Value)
	}
	b.pending[p] = flow
	http.SetCookie(w, &http.Cookie{Name: "cude_" + p, Value: flow.Cookie, Path: b.prefix + "/oauth/" + p + "/callback", HttpOnly: true, Secure: strings.HasPrefix(c.redirect, "https:"), SameSite: http.SameSiteLaxMode, MaxAge: 600})
	return c.authorization(flow.State, flow.Verifier), nil
}
func (b *integrationStore) callback(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/oauth/"), "/callback")
	if r.Method != "GET" || !slices.Contains(providers, p) || p == "infisical" || r.URL.Path != "/oauth/"+p+"/callback" {
		http.NotFound(w, r)
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	flow, ok := b.pending[p]
	cookie, e := singleCookie(r, "cude_"+p)
	query, parseErr := url.ParseQuery(r.URL.RawQuery)
	if !ok || e != nil || parseErr != nil || len(query["state"]) != 1 || len(query["code"]) > 1 || len(query["error"]) > 1 || query.Has("code") && query.Has("error") || len(query.Get("code")) > 8192 || !equal(cookie.Value, flow.Cookie) || !equal(query.Get("state"), flow.State) || !time.Now().Before(flow.Expires) || flow.Version != b.data.Version || !b.authorizedCallback(r, flow) {
		http.Error(w, "This sign-in has expired or changed. Return to Integrations and start again.", 400)
		return
	}
	delete(b.pending, p)
	b.guard = func() bool { return time.Now().Before(flow.Expires) && b.authorizedCallback(r, flow) }
	defer func() { b.guard = nil }()
	http.SetCookie(w, &http.Cookie{Name: cookie.Name, Path: b.prefix + r.URL.Path, MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: strings.HasPrefix(b.settings[p].redirect, "https:")})
	ctx, cancel := context.WithTimeout(r.Context(), 9*time.Second)
	defer cancel()
	outcome := "denied"
	if code := query.Get("code"); code != "" && !query.Has("error") {
		if b.access.record(flow.Person, "Authorized integration connection · "+p) != nil {
			accessError(w, accessFailure.Error())
			return
		}
		outcome = "failed"
		auth, err := b.exchange(ctx, p, code, flow.Verifier, "")
		if err == nil && b.syncResources(ctx, p, connection{Auth: auth, Config: b.settings[p].fingerprint(), selection: selection{Org: flow.Org}}, true) == nil {
			outcome = "choose"
			if b.access != nil && b.access.record(flow.Person, "Connected integration · "+p) != nil {
				outcome = "failed"
			}
		}
	}
	http.Redirect(w, r, b.prefix+"/?page=integrations&panel=development&provider="+p+"&result="+outcome, http.StatusSeeOther)
}

func (h *hub) integrationsAPI(w http.ResponseWriter, r *http.Request, decoder *json.Decoder, person Actor) {
	var q integrationRequest
	if decoder.Decode(&q) != nil {
		w.WriteHeader(400)
		return
	}
	if q.Op != "list" && !person.mayConfigure() {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	b := h.integrations
	b.mu.Lock()
	defer b.mu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 9*time.Second)
	defer cancel()
	var err error
	var redirect string
	p := q.Provider
	x, ok := b.data.Connections[p]
	if q.Op != "list" && slices.Contains(providers, p) && q.Version == b.data.Version && slices.Contains([]string{"connect", "disconnect", "refresh", "grant", "addFile", "removeFile"}, q.Op) {
		if h.access.record(person, "Requested integration change · "+p+" · "+q.Op) != nil {
			accessError(w, accessFailure.Error())
			return
		}
		b.guard = func() bool { return h.access.current(person) }
		defer func() { b.guard = nil }()
	}
	switch {
	case q.Op == "list":
	case !slices.Contains(providers, p) || q.Version != b.data.Version:
		err = changed
	case q.Op == "connect":
		redirect, err = b.connect(ctx, w, r, q, person)
	case !ok:
		err = invalidConnection
	case q.Op == "disconnect":
		err = b.put(p, connection{}, true)
	case q.Op == "refresh":
		err = b.syncResources(ctx, p, x, false)
	case p == "figma" && q.Op == "removeFile":
		err = b.removeFigmaFile(x, q.ResourceID)
	case b.stale(p, x):
		err = invalidConnection
	case p == "figma" && q.Op == "addFile":
		err = b.addFigmaFile(ctx, x, q.FileKey)
	case q.Op == "grant":
		allowed := map[string]bool{}
		for _, item := range x.Resources {
			allowed[item.ID] = true
		}
		if len(q.Selected) > 100 {
			err = invalidConnection
			break
		}
		for _, id := range q.Selected {
			if !allowed[id] {
				err = changed
				break
			}
			delete(allowed, id)
		}
		if err == nil {
			x.Selected = append([]string{}, q.Selected...)
			err = b.put(p, x, true)
		}
	default:
		err = changed
	}
	if err != nil {
		w.WriteHeader(409)
		json.NewEncoder(w).Encode(map[string]string{"Error": err.Error()})
		return
	}
	if q.Op != "list" && h.access.record(person, "Integration · "+p+" · "+q.Op) != nil {
		accessError(w, accessFailure.Error())
		return
	}
	v := b.view()
	if !person.mayConfigure() {
		for i, p := range v.Providers {
			v.Providers[i].selection = selection{Resources: []Resource{}, Selected: []string{}}
			v.Providers[i].Callback, v.Providers[i].Scope, v.Providers[i].Missing = "", "", nil
			if p.Stale {
				continue
			}
			for _, res := range p.Resources {
				if slices.Contains(p.Selected, res.ID) {
					v.Providers[i].Resources = append(v.Providers[i].Resources, res)
					v.Providers[i].Selected = append(v.Providers[i].Selected, res.ID)
				}
			}
		}
	}
	v.URL = redirect
	json.NewEncoder(w).Encode(v)
}

func developmentProvider(p string) bool { return p == "github" || p == "gitlab" || p == "azure" }

type Source struct {
	Provider, Group, Name, Key string
}

func (b *integrationStore) sources() []Source {
	var list []Source
	for _, p := range providers {
		x, ok := b.data.Connections[p]
		if !ok || b.stale(p, x) {
			continue
		}
		for _, r := range x.Resources {
			if slices.Contains(x.Selected, r.ID) {
				list = append(list, Source{p, r.Group, r.Name, p + ":" + r.ID})
			}
		}
	}
	return list
}

func (b *integrationStore) authorizedCallback(r *http.Request, flow oauthRequest) bool {
	if flow.Person == localAdmin {
		return true
	}
	if b.access == nil || !flow.Person.mayConfigure() {
		return false
	}
	c, err := singleCookie(r, b.access.sessionName())
	if err != nil || !equal(digest(c.Value), flow.Session) {
		return false
	}
	a := b.access
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.sessions[flow.Session]
	return ok && time.Now().Before(s.Until) && s.ID == flow.Person.ID && a.currentLocked(flow.Person)
}
