package relay

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

type loginAttempt struct {
	Epoch                   uint64
	Cookie, Nonce, Verifier string
	Expires                 time.Time
	Config                  loginConfig
	OAuth                   oauth2.Config
	Provider                *oidc.Provider
}

type profileClaims struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Verified bool   `json:"email_verified"`
	Party    string `json:"azp"`
}

func secureEndpoint(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && len(raw) <= 2048 && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Fragment == "" && !strings.Contains(raw, "#")
}
func validIssuer(raw string) bool { return secureEndpoint(raw) && !strings.Contains(raw, "?") }
func validOrigin(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Hostname() != "" && u.User == nil && raw == u.Scheme+"://"+u.Host && (u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"))
}

var providerError = errors.New("invalid OIDC configuration")

func (a *accessStore) discover(parent context.Context, cfg loginConfig) (*oidc.Provider, oauth2.Config, error) {
	var client oauth2.Config
	if !validIssuer(cfg.Issuer) || !validOrigin(a.origin) {
		return nil, client, providerError
	}
	ctx, cancel := context.WithTimeout(oidc.ClientContext(parent, a.client), 8*time.Second)
	defer cancel()
	provider, err := oidc.NewProvider(ctx, cfg.Issuer)
	if err != nil {
		return nil, client, providerError
	}
	ep := provider.Endpoint()
	var meta struct {
		Keys string   `json:"jwks_uri"`
		Auth []string `json:"token_endpoint_auth_methods_supported"`
	}
	if provider.Claims(&meta) != nil || !secureEndpoint(ep.AuthURL) || !secureEndpoint(ep.TokenURL) || !secureEndpoint(meta.Keys) {
		return nil, client, providerError
	}
	ep.AuthStyle = oauth2.AuthStyleInHeader
	if len(meta.Auth) > 0 && !slices.Contains(meta.Auth, "client_secret_basic") {
		if !slices.Contains(meta.Auth, "client_secret_post") {
			return nil, client, providerError
		}
		ep.AuthStyle = oauth2.AuthStyleInParams
	}
	client = oauth2.Config{ClientID: cfg.ClientID, ClientSecret: cfg.Secret, Endpoint: ep, RedirectURL: a.redirect(), Scopes: []string{oidc.ScopeOpenID, "profile", "email"}}
	return provider, client, nil
}
func (a *accessStore) cookie(w http.ResponseWriter, name, value string, seconds int) {
	path := "/"
	if name == loginCookie {
		path = a.prefix + "/auth/oidc/callback"
	} else if name == sessionCookie {
		name = a.sessionName()
	}
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, MaxAge: seconds, Path: path, Secure: strings.HasPrefix(a.origin, "https://"), HttpOnly: true, SameSite: http.SameSiteLaxMode})
}
func (a *accessStore) login(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	cfg, epoch := a.data.Config, a.loginEpoch
	a.mu.Unlock()
	if !cfg.Enabled {
		http.NotFound(w, r)
		return
	}
	provider, client, e := a.discover(r.Context(), cfg)
	if e != nil {
		http.Redirect(w, r, a.prefix+"/?login=unavailable", 303)
		return
	}
	state := token(32)
	f := loginAttempt{Epoch: epoch, Cookie: token(32), Nonce: token(32), Verifier: oauth2.GenerateVerifier(), Expires: time.Now().Add(5 * time.Minute), Config: cfg, OAuth: client, Provider: provider}
	a.mu.Lock()
	defer a.mu.Unlock()
	for k, flow := range a.pending {
		if time.Now().After(flow.Expires) {
			delete(a.pending, k)
		}
	}
	if len(a.pending) >= 256 || cfg != a.data.Config || epoch != a.loginEpoch {
		http.Redirect(w, r, a.prefix+"/?login=unavailable", 303)
		return
	}
	a.pending[state] = f
	a.cookie(w, loginCookie, f.Cookie, 300)
	http.Redirect(w, r, client.AuthCodeURL(state, oidc.Nonce(f.Nonce), oauth2.S256ChallengeOption(f.Verifier)), 303)
}
func (a *accessStore) consume(r *http.Request) (loginAttempt, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	state := r.URL.Query().Get("state")
	f, ok := a.pending[state]
	c, e := singleCookie(r, loginCookie)
	if !ok || e != nil || !equal(f.Cookie, c.Value) {
		return loginAttempt{}, false
	}
	delete(a.pending, state)
	return f, time.Now().Before(f.Expires) && f.Config == a.data.Config
}
func (a *accessStore) callback(r *http.Request) string {
	f, ok := a.consume(r)
	q, parseErr := url.ParseQuery(r.URL.RawQuery)
	var metadata struct {
		IssuerRequired bool `json:"authorization_response_iss_parameter_supported"`
	}
	if !ok || parseErr != nil || f.Provider == nil || f.Provider.Claims(&metadata) != nil || metadata.IssuerRequired && !q.Has("iss") || len(q["iss"]) > 1 || len(q.Get("code")) > 8192 || q.Has("error") || q.Get("code") == "" || len(q["code"]) != 1 || len(q["state"]) != 1 || q.Has("iss") && q.Get("iss") != f.Config.Issuer {
		return ""
	}
	ctx, cancel := context.WithTimeout(oidc.ClientContext(r.Context(), a.client), 9*time.Second)
	defer cancel()
	tok, err := f.OAuth.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(f.Verifier))
	if err != nil {
		return ""
	}
	raw, _ := tok.Extra("id_token").(string)
	id, err := f.Provider.Verifier(&oidc.Config{ClientID: f.Config.ClientID}).Verify(ctx, raw)
	if err != nil || id.Issuer != f.Config.Issuer || id.Subject == "" || len(id.Subject) > 255 || !equal(id.Nonce, f.Nonce) || id.IssuedAt.IsZero() || id.IssuedAt.After(time.Now().Add(time.Minute)) {
		return ""
	}
	if id.AccessTokenHash != "" && id.VerifyAccessToken(tok.AccessToken) != nil {
		return ""
	}
	var claims profileClaims
	if id.Claims(&claims) != nil || (claims.Party != "" || len(id.Audience) > 1) && claims.Party != f.Config.ClientID {
		return ""
	}
	if (!claims.Verified || claims.Email == "") && secureEndpoint(f.Provider.UserInfoEndpoint()) {
		info, e := f.Provider.UserInfo(ctx, oauth2.StaticTokenSource(tok))
		var profile profileClaims
		if e != nil || info.Subject != id.Subject || info.Claims(&profile) != nil || !profile.Verified || !info.EmailVerified || claims.Email != "" && normalizeEmail(claims.Email) != normalizeEmail(info.Email) {
			return ""
		}
		claims.Email, claims.Verified = info.Email, true
	}
	email := normalizeEmail(claims.Email)
	if !claims.Verified || email == "" {
		return ""
	}
	subject := digest(encoded([]string{id.Issuer, id.Subject}))
	return a.admitLogin(f, subject, email, personName(claims.Name, email))
}

// Bind the invitation exactly once. Future logins require the same issuer and subject.
func (a *accessStore) admitLogin(flow loginAttempt, id, email, name string) string {
	cfg := flow.Config
	a.mu.Lock()
	defer a.mu.Unlock()
	if flow.Epoch != a.loginEpoch || !time.Now().Before(flow.Expires) || !cfg.Enabled || cfg != a.data.Config {
		return ""
	}
	next := a.data
	next.Users = slices.Clone(next.Users)
	now := time.Now().UTC()
	var found *userRecord
	for i, u := range next.Users {
		if u.ID == id {
			if u.Disabled || u.Email != email {
				return ""
			}
			found = &next.Users[i]
		} else if u.Email == email {
			return ""
		}
	}
	event := "Signed in with Single Sign On"
	if found == nil {
		next.Invitations = slices.Clone(next.Invitations)
		for i, v := range next.Invitations {
			if v.Email == email && pendingInvite(v) {
				next.Invitations[i].Status = "Accepted"
				next.Users = append(next.Users, userRecord{Actor: Actor{ID: id, Name: name, Email: email, Method: "OIDC", Role: v.Role}})
				found = &next.Users[len(next.Users)-1]
				event = "Accepted invitation and signed in"
				next.Version++
				break
			}
		}
	}
	if found == nil {
		return ""
	}
	found.LastLogin = now
	found.Name = name
	a.expire("")
	if len(a.sessions) >= 4096 || a.commit(next, found.Actor, event) != nil {
		return ""
	}
	raw := token(32)
	a.sessions[digest(raw)] = browserSession{ID: id, Until: now.Add(8 * time.Hour)}
	return raw
}
func (a *accessStore) signOut(w http.ResponseWriter, r *http.Request, person Actor) {
	if c, e := r.Cookie(a.sessionName()); e == nil {
		a.mu.Lock()
		delete(a.sessions, digest(c.Value))
		a.mu.Unlock()
	}
	a.cookie(w, sessionCookie, "", -1)
	if a.record(person, "Signed out") != nil {
		accessError(w, accessFailure.Error())
		return
	}
	json.NewEncoder(w).Encode(true)
}
func (a *accessStore) authHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		w.WriteHeader(405)
		return
	}
	switch r.URL.Path {
	case "/auth/status":
		a.mu.Lock()
		enabled := a.data.Config.Enabled
		a.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"Enabled": enabled})
	case "/auth/oidc/login":
		a.login(w, r)
	case "/auth/oidc/callback":
		raw := a.callback(r)
		a.cookie(w, loginCookie, "", -1)
		if raw == "" {
			http.Redirect(w, r, a.prefix+"/?login=failed", 303)
			return
		}
		a.cookie(w, sessionCookie, raw, 8*3600)
		http.Redirect(w, r, a.prefix+"/?login=success", 303)
	default:
		http.NotFound(w, r)
	}
}
