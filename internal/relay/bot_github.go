package relay

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func botSigningKey(raw string) *rsa.PrivateKey {
	block, rest := pem.Decode([]byte(raw))
	if block == nil || len(strings.TrimSpace(string(rest))) != 0 || len(block.Headers) != 0 {
		return nil
	}
	var key *rsa.PrivateKey
	switch block.Type {
	case "RSA PRIVATE KEY":
		key, _ = x509.ParsePKCS1PrivateKey(block.Bytes)
	case "PRIVATE KEY":
		k, _ := x509.ParsePKCS8PrivateKey(block.Bytes)
		key, _ = k.(*rsa.PrivateKey)
	}
	if key == nil || key.N.BitLen() < 2048 || key.N.BitLen() > 4096 || key.Validate() != nil {
		return nil
	}
	return key
}

func appAssertion(v *botBinding, now time.Time) (string, error) {
	key := botSigningKey(v.secret)
	if key == nil {
		return "", errBotIdentity
	}
	encode := func(v any) string { return base64.RawURLEncoding.EncodeToString([]byte(encoded(v))) }
	raw := encode(fields{"alg": "RS256", "typ": "JWT"}) + "." + encode(fields{"iss": strconv.FormatInt(v.status.AppID, 10), "iat": now.Add(-time.Minute).Unix(), "exp": now.Add(5 * time.Minute).Unix()})
	hash := sha256.Sum256([]byte(raw))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, hash[:])
	if err != nil {
		return "", errBotIdentity
	}
	return raw + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

func readOnlyApp(permissions map[string]string) bool {
	if permissions["contents"] != "read" {
		return false
	}
	for k, v := range permissions {
		if v != "read" || (k != "metadata" && k != "contents" && k != "pull_requests") {
			return false
		}
	}
	return true
}

func (b *botProbe) github(ctx context.Context) (err error) {
	cfg := b.binding.status
	jwt, err := appAssertion(b.binding, time.Now())
	if err != nil {
		return err
	}
	path := "/app/installations/" + strconv.FormatInt(cfg.InstallationID, 10)
	var install struct {
		ID          int64
		AppID       int64 `json:"app_id"`
		Account     struct{ ID int64 }
		Selection   string          `json:"repository_selection"`
		Suspended   json.RawMessage `json:"suspended_at"`
		Permissions map[string]string
	}
	if b.read(ctx, jwt, path, &install) != nil || install.ID != cfg.InstallationID || install.AppID != cfg.AppID || install.Account.ID != cfg.OwnerID ||
		install.Selection != "selected" || string(install.Suspended) != "null" || !readOnlyApp(install.Permissions) {
		return errBotIdentity
	}
	var issued struct {
		Token       string
		Expires     time.Time `json:"expires_at"`
		Permissions map[string]string
	}
	permissions := fields{"contents": "read"}
	if b.report.Review != nil {
		if install.Permissions["pull_requests"] != "read" {
			return errBotIdentity
		}
		permissions["pull_requests"] = "read"
	}
	body := encoded(fields{"repository_ids": []int64{b.id}, "permissions": permissions})
	_, exchangeErr := b.request(ctx, jwt, "POST", path+"/access_tokens", body, &issued)
	if !botToken(issued.Token) {
		return errBotIdentity
	}
	// Even a rejected, over-scoped or canceled exchange must release its token.
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		defer cancel()
		if _, e := b.request(cleanup, issued.Token, "DELETE", "/installation/token", "", nil); e != nil {
			err = errBotRevoke
		}
	}()
	if exchangeErr != nil || !readOnlyApp(issued.Permissions) || (b.report.Review != nil && issued.Permissions["pull_requests"] != "read") || !issued.Expires.After(time.Now().Add(20*time.Second)) || issued.Expires.After(time.Now().Add(65*time.Minute)) {
		return errBotIdentity
	}
	var repos struct {
		Count        int `json:"total_count"`
		Repositories []struct {
			ID    int64
			Name  string `json:"full_name"`
			Owner struct {
				ID    int64
				Login string
			}
			Archived, Disabled *bool
		}
	}
	if b.read(ctx, issued.Token, "/installation/repositories", &repos) != nil || repos.Count != 1 || len(repos.Repositories) != 1 {
		return errBotIdentity
	}
	r := repos.Repositories[0]
	if r.ID != b.id || r.Owner.ID != cfg.OwnerID || !validRepo(r.Name, true) || !strings.HasPrefix(r.Name, r.Owner.Login+"/") ||
		r.Archived == nil || *r.Archived || r.Disabled == nil || *r.Disabled {
		return errBotIdentity
	}
	prefix := "/repos/" + r.Name
	var rules []struct {
		Type       string
		Parameters struct {
			Reviews  int  `json:"required_approving_review_count"`
			Dismiss  bool `json:"dismiss_stale_reviews_on_push"`
			LastPush bool `json:"require_last_push_approval"`
		}
	}
	if e := b.read(ctx, issued.Token, prefix+"/rules/branches/"+url.PathEscape(b.plan.Final), &rules); e != nil {
		return errBotRules
	}
	noForce := false
	for _, rule := range rules {
		if rule.Type == "non_fast_forward" {
			noForce = true
		}
		if rule.Type == "pull_request" && rule.Parameters.Dismiss && rule.Parameters.LastPush {
			b.report.ReviewCount = max(b.report.ReviewCount, rule.Parameters.Reviews)
		}
	}
	if !noForce || b.report.ReviewCount < 1 {
		return errBotRules
	}
	b.report.Identity = "github-app:" + strconv.FormatInt(cfg.AppID, 10)
	return b.branches(ctx, issued.Token, prefix)
}
