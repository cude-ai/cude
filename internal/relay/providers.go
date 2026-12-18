package relay

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Provider destinations and operations stay on the hub. No runner or browser can supply a URL.
type providerConfig struct {
	id, secret, authorize, exchange, refresh, scope, api, redirect string
	missing                                                        []string
}

var providers = []string{"github", "gitlab", "azure", "cloudflare", "figma", "infisical"}
var tenantID = regexp.MustCompile("^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$")
var providerFailure = errors.New("Provider request failed. Check access, registration and network settings, then reconnect or refresh.")
var invalidConnection = errors.New("Access is missing, expired or changed. Reconnect and review the selection.")

func config(p, origin string) providerConfig {
	return organizationConfig(p, origin, "")
}
func organizationConfig(p, origin, prefix string) providerConfig {
	c := providerConfig{redirect: origin + prefix + "/oauth/" + p + "/callback", missing: []string{}}
	// Application credentials for the initial organization must never be
	// inherited by an organization added later, including machine identities.
	lookup := os.Getenv
	if prefix != "" {
		var configs map[string]map[string]string
		if json.Unmarshal([]byte(os.Getenv("CUDE_ORGANIZATION_PROVIDERS")), &configs) != nil {
			configs = nil
		}
		local := configs[strings.TrimPrefix(prefix, "/o/")]
		lookup = func(name string) string { return local[name] }
	}
	read := func(s string) string {
		name := "CUDE_" + strings.ToUpper(p) + "_" + s
		v := strings.TrimSpace(lookup(name))
		if v == "" {
			c.missing = append(c.missing, name)
		}
		return v
	}
	c.id = read("CLIENT_ID")
	if p != "gitlab" {
		c.secret = read("CLIENT_SECRET")
	}
	if !validURL(origin) {
		c.missing = append(c.missing, "CUDE_PUBLIC_URL")
	}
	switch p {
	case "github":
		c.authorize = "https://github.com/login/oauth/authorize"
		c.exchange = "https://github.com/login/oauth/access_token"
		c.scope = "offline_access"
		c.api = "https://api.github.com"
	case "figma":
		c.authorize = "https://www.figma.com/oauth"
		c.api = "https://api.figma.com/v1"
		c.exchange = c.api + "/oauth/token"
		c.refresh = c.api + "/oauth/refresh"
		c.scope = "file_metadata:read"
	case "gitlab":
		c.authorize = "https://gitlab.com/oauth/authorize"
		c.exchange = "https://gitlab.com/oauth/token"
		c.scope = "read_api"
		c.api = "https://gitlab.com/api/v4"
	case "azure":
		tenant := read("TENANT_ID")
		if tenant != "" && !tenantID.MatchString(tenant) {
			c.missing = append(c.missing, "CUDE_AZURE_TENANT_ID (GUID)")
		}
		root := "https://login.microsoftonline.com/" + tenant + "/oauth2/v2.0/"
		c.authorize = root + "authorize"
		c.exchange = root + "token"
		c.scope = "499b84ac-1321-427f-aa17-267ca6975798/.default offline_access"
		c.api = "https://dev.azure.com"
	case "cloudflare":
		c.authorize = "https://dash.cloudflare.com/oauth2/auth"
		c.exchange = "https://dash.cloudflare.com/oauth2/token"
		c.scope = read("SCOPES")
		c.api = "https://api.cloudflare.com/client/v4"
	case "infisical":
		c.redirect = ""
		region := lookup("CUDE_INFISICAL_REGION")
		if region == "" {
			region = "us"
		}
		if region != "eu" && region != "us" {
			c.missing = append(c.missing, "CUDE_INFISICAL_REGION (us or eu)")
		}
		c.api = "https://" + region + ".infisical.com/api/v1"
		c.exchange = c.api + "/auth/universal-auth/login"
		c.scope = "Machine identity"
	}
	return c
}

func (c providerConfig) fingerprint() string {
	return digest(encoded([]string{c.id, c.authorize, c.api, c.scope, c.redirect}))
}
func (c providerConfig) authorization(state, verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	params := url.Values{"client_id": {c.id}, "redirect_uri": {c.redirect}, "response_type": {"code"}, "scope": {c.scope}, "state": {state}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}}
	return c.authorize + "?" + params.Encode()
}

func (b *integrationStore) call(ctx context.Context, endpoint, access, content, body string, data any) (http.Header, error) {
	method := "GET"
	if content != "" {
		// Resource endpoints are read-only. Only authentication exchanges can receive a POST.
		allowed := false
		for _, c := range b.settings {
			if (c.exchange == endpoint || (c.refresh != "" && c.refresh == endpoint)) && access == "" {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil, invalidConnection
		}
		method = "POST"
	}
	r, err := http.NewRequestWithContext(ctx, method, endpoint, strings.NewReader(body))
	if err != nil {
		return nil, providerFailure
	}
	r.Header.Set("Accept", "application/json")
	r.Header.Set("User-Agent", "cude/"+version)
	if content != "" {
		r.Header.Set("Content-Type", content)
		if c, ok := b.settings["figma"]; ok && (endpoint == c.exchange || endpoint == c.refresh) {
			r.SetBasicAuth(c.id, c.secret)
		}
	}
	if access != "" {
		r.Header.Set("Authorization", "Bearer "+access)
	}
	res, err := b.client.Do(r)
	if err != nil {
		return nil, providerFailure
	}
	defer res.Body.Close()
	if c, ok := b.settings["figma"]; ok && strings.HasPrefix(endpoint, c.api+"/files/") {
		if res.StatusCode == http.StatusTooManyRequests {
			return nil, errors.New("Figma has temporarily limited requests. Wait before trying again.")
		}
		if res.StatusCode == 403 || res.StatusCode == 404 {
			return nil, errors.New("Figma could not open this file. Check the link and account access.")
		}
	}
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return nil, invalidConnection
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, providerFailure
	}
	if data != nil {
		raw, err := io.ReadAll(io.LimitReader(res.Body, 12<<20))
		if err != nil || json.Unmarshal(raw, data) != nil {
			return nil, providerFailure
		}
	}
	return res.Header, nil
}

type credentials struct {
	Access, Refresh string
	Until           time.Time
}

func (b *integrationStore) exchange(ctx context.Context, p, code, verifier, refresh string) (credentials, error) {
	c := b.settings[p]
	if len(c.missing) > 0 {
		return credentials{}, invalidConnection
	}
	content := "application/x-www-form-urlencoded"
	form := url.Values{"client_id": {c.id}, "redirect_uri": {c.redirect}}
	if c.secret != "" {
		form.Set("client_secret", c.secret)
	}
	if refresh != "" {
		form.Set("grant_type", "refresh_token")
		form.Set("refresh_token", refresh)
	} else {
		form.Set("grant_type", "authorization_code")
		form.Set("code", code)
		form.Set("code_verifier", verifier)
	}
	endpoint := c.exchange
	if p == "figma" {
		// Figma authenticates the client via HTTP Basic, including on the separate refresh endpoint.
		form.Del("client_id")
		form.Del("client_secret")
		if refresh != "" {
			endpoint = c.refresh
			form = url.Values{"refresh_token": {refresh}}
		}
	}
	body := form.Encode()
	if p == "infisical" {
		content = "application/json"
		body = encoded(map[string]string{"clientId": c.id, "clientSecret": c.secret})
	}
	var result struct {
		Access      string `json:"access_token"`
		Refresh     string `json:"refresh_token"`
		Lifetime    int    `json:"expires_in"`
		AccessToken string
		ExpiresIn   int
	}
	if _, err := b.call(ctx, endpoint, "", content, body, &result); err != nil {
		return credentials{}, err
	}
	if p == "infisical" {
		result.Access = result.AccessToken
		result.Lifetime = result.ExpiresIn
		if result.Lifetime == 0 {
			result.Lifetime = 300
		}
	}
	if result.Access == "" || (p == "figma" && (result.Lifetime <= 0 || (refresh == "" && result.Refresh == ""))) {
		return credentials{}, invalidConnection
	}
	if result.Refresh == "" {
		result.Refresh = refresh
	}
	auth := credentials{Access: result.Access, Refresh: result.Refresh}
	if result.Lifetime > 0 {
		auth.Until = time.Now().Add(time.Duration(result.Lifetime) * time.Second)
	}
	return auth, nil
}

type Resource struct{ ID, Group, Name string }

func (b *integrationStore) discover(ctx context.Context, p string, x connection) ([]Resource, bool, error) {
	c := b.settings[p]
	if p == "figma" {
		return b.figmaFiles(ctx, x)
	}
	rows := []Resource{}
	seen := map[string]bool{}
	add := func(id, group, name string) {
		if id != "" && name != "" && group != "" && len(id) < 200 && len(group) < 500 && len(name) < 500 && !seen[id] {
			rows = append(rows, Resource{id, group, name})
			seen[id] = true
		}
	}
	githubPages := 0
	var cursor string
	for page := 1; page <= 10; page++ {
		get := func(path string, data any) (http.Header, error) {
			return b.call(ctx, c.api+path, x.Auth.Access, "", "", data)
		}
		pg := strconv.Itoa(page)
		more := false
		switch p {
		case "github":
			var orgs struct{ Installations []struct{ ID int64 } }
			header, e := get("/user/installations?per_page=100&page="+pg, &orgs)
			if e != nil || orgs.Installations == nil {
				return nil, false, providerFailure
			}
			for _, org := range orgs.Installations {
				if org.ID <= 0 {
					continue
				}
				for batch := 1; batch <= 10; batch++ {
					if githubPages >= 10 {
						return rows, true, nil
					}
					githubPages++
					var items struct {
						Repositories []struct {
							ID    int64
							Name  string
							Owner struct{ Login string }
						}
					}
					h, err := get("/user/installations/"+strconv.FormatInt(org.ID, 10)+"/repositories?per_page=100&page="+strconv.Itoa(batch), &items)
					if err != nil || items.Repositories == nil {
						return nil, false, providerFailure
					}
					for _, i := range items.Repositories {
						if i.ID > 0 && validRepo(i.Owner.Login+"/"+i.Name, true) {
							add(strconv.FormatInt(i.ID, 10), i.Owner.Login, i.Name)
						}
					}
					if !strings.Contains(h.Get("Link"), `rel="next"`) {
						break
					}
					if batch == 10 {
						return rows, true, nil
					}
				}
			}
			more = strings.Contains(header.Get("Link"), `rel="next"`)
		case "gitlab":
			var items []struct {
				ID        int64
				Path      string
				Namespace struct {
					Path string `json:"full_path"`
				}
			}
			h, e := get("/projects?membership=true&simple=true&per_page=100&order_by=id&sort=asc&page="+pg, &items)
			if e != nil || items == nil {
				return nil, false, providerFailure
			}
			for _, i := range items {
				if i.ID > 0 {
					add(strconv.FormatInt(i.ID, 10), i.Namespace.Path, i.Path)
				}
			}
			more = h.Get("X-Next-Page") != "" || strings.Contains(h.Get("Link"), `rel="next"`)
		case "azure":
			if !domain.MatchString(x.Org) {
				return nil, false, invalidConnection
			}
			var items struct{ Value []struct{ ID, Name string } }
			path := "/" + x.Org + "/_apis/projects?api-version=7.1&$top=100"
			if cursor != "" {
				path += "&continuationToken=" + url.QueryEscape(cursor)
			}
			h, e := get(path, &items)
			if e != nil || items.Value == nil {
				return nil, false, providerFailure
			}
			for _, i := range items.Value {
				if tenantID.MatchString(i.ID) {
					add(i.ID, x.Org, i.Name)
				}
			}
			cursor = h.Get("x-ms-continuationtoken")
			more = cursor != ""
		case "cloudflare":
			var items struct {
				Success bool
				Result  []struct {
					ID, Name string
					Account  struct{ Name, ID string }
				}
				Info struct {
					Pages int `json:"total_pages"`
				} `json:"result_info"`
			}
			_, e := get("/zones?per_page=50&page="+pg, &items)
			if e != nil || !items.Success || items.Result == nil {
				return nil, false, providerFailure
			}
			for _, i := range items.Result {
				add(i.ID, i.Account.Name+" · "+i.Account.ID, i.Name)
			}
			more = page < items.Info.Pages
		case "infisical":
			var items struct {
				Projects []struct{ ID, Name, OrgID string }
			}
			_, e := get("/projects", &items)
			if e != nil || items.Projects == nil {
				return nil, false, providerFailure
			}
			for _, i := range items.Projects {
				add(i.ID, i.OrgID, i.Name)
			}
		default:
			return nil, false, invalidConnection
		}
		if !more {
			return rows, false, nil
		}
	}
	return rows, true, nil
}
