package relay

import (
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const statusTestHead = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

func setupStatus(t *testing.T, f *botFixture, feature bool) gitProposal {
	t.Helper()
	s := &f.h.machines["runner"].State
	if feature {
		s.Plan.Branching, s.Plan.MergeAuthority = "feature", "authorized-bot"
		s.Plan.Features = []Feature{{ID: "scope", Revision: 1, FeatureDraft: FeatureDraft{TaskIDs: []string{"one"}}}}
	}
	p, _, e := s.gitCandidate("first", "one", f.args.Version, f.args.Revision)
	if e != nil {
		t.Fatal(e)
	}
	f.args.Fingerprint = p.Fingerprint
	github := f.cfg.AppID != 0
	prefix, requests := "/api/v4/projects/1", "/merge_requests"
	if github {
		prefix, requests = "/repos/sandbox/repo", "/pulls"
	}
	sourceReads, featureReads, lists := 0, 0, 0
	f.status = func(r *http.Request) *http.Response {
		failure := f.failure
		head := statusTestHead
		data := "package lib\nconst Size = 3\n"
		if failure == "tamper" {
			data += "// unapproved\n"
		}
		blob := fmt.Sprintf("%x", sha1.Sum([]byte(fmt.Sprintf("blob %d\x00%s", len(data), data))))
		uri := strings.TrimPrefix(r.URL.Path, prefix)
		if strings.HasPrefix(uri, "/branches/") || strings.HasPrefix(uri, "/repository/branches/") {
			if strings.HasSuffix(uri, "/main") {
				return nil
			}
			name, sha := p.Branch, head
			if strings.HasSuffix(uri, "/"+p.Branch) {
				sourceReads++
				if failure == "absent" || failure == "orphan" || failure == "closed deleted" {
					return botResponse(404, nil)
				}
				if failure == "collision" || failure == "late source" && sourceReads > 1 {
					sha = p.Base
				}
			} else if feature && strings.HasSuffix(uri, "/"+p.Target) {
				featureReads++
				if failure == "missing feature" || failure == "late feature" && featureReads > 1 {
					return botResponse(404, nil)
				}
				name, sha = p.Target, p.Base
			} else {
				t.Fatal("wrong branch")
			}
			return botResponse(200, fields{"name": name, "commit": fields{"id": sha, "sha": sha}})
		}
		switch uri {
		case requests, requests + "/17":
			detail := uri == requests+"/17"
			if !detail {
				lists++
				q := r.URL.Query()
				if q.Get("state") != "all" || q.Get("per_page") != "2" || q.Has("base") || q.Has("target_branch") ||
					github && q.Get("head") != "sandbox:"+p.Branch || !github && (q.Get("scope") != "all" || q.Get("source_branch") != p.Branch) {
					t.Fatal("search must include historical and retargeted requests")
				}
				switch failure {
				case "absent", "branch only":
					return botResponse(200, []fields{})
				case "null":
					return botResponse(200, nil)
				case "late request":
					if lists == 1 {
						return botResponse(200, []fields{})
					}
				}
			}
			sourceID, target, n := 1, p.Target, 17
			if failure == "fork" {
				sourceID = 8
			}
			if failure == "retarget" {
				target = "elsewhere"
			}
			if failure == "changed head" && detail {
				head = p.Base
			}
			if failure == "wrong number" && detail {
				n++
			}
			row := fields{"title": "private-title", "body": labTestSecret, "draft": failure == "draft"}
			if github {
				row["number"], row["state"], row["merged"], row["merged_at"] = n, "open", false, nil
				row["head"] = fields{"ref": p.Branch, "sha": head, "repo": fields{"id": sourceID}}
				row["base"] = fields{"ref": target, "sha": p.Base, "repo": fields{"id": 1}}
				if failure != "pending" {
					row["mergeable"] = failure != "conflict"
				}
				if failure == "merged" {
					row["state"], row["merged"], row["merged_at"] = "closed", true, "2026-03-01T10:00:00Z"
				}
			} else {
				row["iid"], row["state"], row["project_id"] = n, "opened", 1
				row["source_project_id"], row["target_project_id"], row["sha"] = sourceID, 1, head
				row["source_branch"], row["target_branch"] = p.Branch, target
				row["detailed_merge_status"], row["has_conflicts"] = "mergeable", failure == "conflict"
				if failure == "pending" {
					row["detailed_merge_status"] = "checking"
				}
				if failure == "merged" {
					row["state"] = "merged"
				}
			}
			if failure == "closed" || failure == "closed deleted" || failure == "changed state" && lists > 1 {
				row["state"] = "closed"
			}
			if failure == "no draft" {
				delete(row, "draft")
			}
			if detail {
				return botResponse(200, row)
			}
			if failure == "duplicate" {
				return botResponse(200, []fields{row, row})
			}
			res := botResponse(200, []fields{row})
			if failure == "pagination" {
				res.Header.Set("Link", `<https://unexpected.invalid/>; rel="next"`)
			}
			return res
		case "/commits/" + head, "/repository/commits/" + head:
			parent, msg := p.Base, p.CommitMessage
			if failure == "parent" {
				parent = head
			}
			if failure == "message" {
				msg += " unapproved"
			}
			if !github {
				return botResponse(200, fields{"id": head, "parent_ids": []string{parent}, "message": msg + "\n"})
			}
			file := fields{"status": "modified", "filename": "src/lib.go", "sha": blob}
			if failure == "rename" {
				file["status"] = "renamed"
			}
			files := []fields{file}
			if failure == "extra file" {
				files = append(files, file)
			}
			return botResponse(200, fields{"sha": head, "parents": []fields{{"sha": parent}}, "commit": fields{"message": msg}, "files": files})
		case "/repository/commits/" + head + "/diff":
			file := fields{"old_path": "src/lib.go", "new_path": "src/lib.go", "a_mode": "100644", "b_mode": "100644", "new_file": false, "deleted_file": false, "renamed_file": failure == "rename", "collapsed": failure == "collapsed"}
			if failure == "mode" {
				file["b_mode"] = "100755"
			}
			if failure == "extra file" {
				return botResponse(200, []fields{file, file})
			}
			return botResponse(200, []fields{file})
		case "/git/blobs/" + blob, "/repository/files/src/lib.go":
			if !github && r.URL.Query().Get("ref") != head {
				t.Fatal("mutable file read")
			}
			if failure == "stale grant" {
				f.h.integrations.generation.Add(1)
			}
			if failure == "bad blob" {
				blob = p.Base
			}
			if failure == "error" {
				return botResponse(503, fields{"error": appTestSecret})
			}
			return botResponse(200, fields{"sha": blob, "blob_id": blob, "file_path": "src/lib.go", "commit_id": head, "content": base64.StdEncoding.EncodeToString([]byte(data)), "encoding": "base64", "size": len(data)})
		}
		return nil
	}
	return p
}

func TestBotStatus(t *testing.T) {
	for _, provider := range []string{"github", "gitlab"} {
		t.Run(provider, func(t *testing.T) {
			f := mockBot(t, provider)
			h := f.h
			p := setupStatus(t, f, false)
			if _, e := h.setBot(f.cfg); e != nil {
				t.Fatal(e)
			}
			query := gitStatusInput{f.args, statusTestHead}
			check := func() (any, error) { return h.gitStatus(t.Context(), query, localAdmin, "") }
			for _, head := range []string{"", "HEAD", p.Base, strings.Repeat("0", 40), strings.Repeat("f", 64)} {
				if _, err := h.gitStatus(t.Context(), gitStatusInput{f.args, head}, localAdmin, ""); err == nil || f.calls != 0 {
					t.Fatal("invalid head reached provider")
				}
			}
			if _, err := h.gitStatus(t.Context(), query, Actor{}, ""); err == nil || f.calls != 0 {
				t.Fatal("non-admin admitted")
			}
			for _, tc := range []struct{ name, state, conflict string }{
				{"absent", "not-found", "unknown"}, {"branch only", "not-found", "unknown"}, {"open", "open", "none-reported"}, {"open", "open", "none-reported"},
				{"draft", "open", "none-reported"}, {"conflict", "open", "conflicting"}, {"pending", "open", "unknown"}, {"closed", "closed", "unknown"}, {"closed deleted", "closed", "unknown"}, {"merged", "merged", "unknown"},
			} {
				f.failure = tc.name
				v, err := check()
				if err != nil {
					t.Fatal(tc.name, err)
				}
				report := v.(botReport)
				r := report.Review
				missing := tc.name == "absent" || tc.name == "closed deleted"
				if report.WritesEnabled || (report.Source == "not-found") != missing || r == nil || r.ExpectedHead != statusTestHead || r.Route != p.Requests[0] || r.FilesChecked != (tc.name != "absent") ||
					r.State != tc.state || r.Draft != (tc.name == "draft") || r.Conflict != tc.conflict || (r.Number == 17) != (tc.state != "not-found") ||
					strings.Contains(encoded(report), "private-title") || strings.Contains(encoded(report), labTestSecret) || strings.Contains(encoded(report), "package lib") {
					t.Fatal("unsafe or unexpected status", tc.name)
				}
			}
			failures := []string{"orphan", "collision", "late source", "changed state", "late request", "null", "no draft", "fork", "retarget", "wrong number", "changed head", "duplicate", "pagination", "parent", "message", "rename", "extra file", "tamper", "bad blob", "error", "moved late"}
			if provider == "github" {
				failures = append(failures, "missing install permission", "missing token permission", "revoke failure")
			} else {
				failures = append(failures, "mode", "collapsed")
			}
			for _, failure := range append(failures, "stale grant") {
				f.failure, f.destinations = failure, 0
				setupStatus(t, f, false)
				v, e := check()
				if v != nil || e == nil || strings.Contains(e.Error(), appTestSecret) || strings.Contains(e.Error(), labTestSecret) {
					t.Fatal("unsafe status", failure)
				}
			}
			if provider == "github" && (f.issued == 0 || f.issued != f.revoked) {
				t.Fatal("missing token cleanup")
			}
		})
	}
}

func TestBotStatusFeatureAndMCP(t *testing.T) {
	f := mockBot(t, "gitlab")
	h := f.h
	p := setupStatus(t, f, true)
	if _, err := h.setBot(f.cfg); err != nil {
		t.Fatal(err)
	}
	q := gitStatusInput{f.args, statusTestHead}
	out, e := h.botCommand(t.Context(), "status", strings.NewReader(encoded(q)))
	if e != nil {
		t.Fatal(e)
	}
	report := out.(botReport)
	if report.Intermediate != "at-base" || report.Review.Route.Target != p.Target || report.Review.Route.RequiresHumanApproval || report.WritesEnabled {
		t.Fatal("wrong review route")
	}
	if _, e = h.botCommand(t.Context(), "status", strings.NewReader(encoded(f.args))); e == nil {
		t.Fatal("missing head accepted")
	}
	if _, e = h.gitPreflight(t.Context(), f.args, localAdmin, ""); e != errBotCollision {
		t.Fatal("preflight no longer rejects existing branches")
	}
	handler := h.handler()
	for _, scope := range []string{"read", "work", "manage"} {
		key := mintMCP(t, h, scope)
		list := rpc(t, handler, key.Secret, "", "tools/list", fields{}, 200)
		body := rpc(t, handler, key.Secret, "", "tools/call", fields{"name": "cude_git_status", "arguments": q}, 200)
		if strings.Contains(list, "cude_git_status") != (scope == "manage") || strings.Contains(body, "structuredContent") != (scope == "manage") || strings.Contains(body, labTestSecret) {
			t.Fatal("bad scope", scope)
		}
	}
	if !strings.Contains(encoded(h.access.recent()), "Sandbox bot status") || strings.Contains(encoded(h.access.recent()), labTestSecret) {
		t.Fatal("audit")
	}
	for _, failure := range []string{"missing feature", "late feature"} {
		f.failure = failure
		setupStatus(t, f, true)
		if _, e = h.gitStatus(t.Context(), q, localAdmin, ""); e == nil {
			t.Fatal(failure)
		}
	}
}
