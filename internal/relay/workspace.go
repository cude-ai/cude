package relay

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const maxSourceBytes = 24 << 10

var sourcePath = regexp.MustCompile(`^([a-zA-Z0-9_][a-zA-Z0-9_.-]*/)*[a-zA-Z0-9_][a-zA-Z0-9_.-]*\.(c|cc|cpp|cs|css|go|h|hpp|html|java|js|jsx|kt|md|mjs|php|py|rb|rs|scss|sql|swift|ts|tsx|vue)$`)
var sensitivePath = regexp.MustCompile(`(?i)(secret|credential|private[-_]?key|password|token|(^|/)env\.)`)
var invalidDraft = errors.New("The draft must update selected files only, with distinct paths, nonempty content and up to 24 KiB of text.")
var workspaceFailure = errors.New("Cannot prepare the private task directory. Check runner permissions and free space.")

func validPaths(paths []string) bool {
	if len(paths) == 0 || len(paths) > 8 {
		return false
	}
	seen := map[string]bool{}
	for _, name := range paths {
		key := strings.ToLower(name)
		if len(name) > 200 || !sourcePath.MatchString(name) || sensitivePath.MatchString(name) || strings.Contains(name, "..") || strings.Contains(name, "./") || seen[key] {
			return false
		}
		seen[key] = true
	}
	return true
}
func sourceText(data string) bool {
	return utf8.ValidString(data) && !strings.ContainsFunc(data, func(r rune) bool {
		return r < 32 && r != '\t' && r != '\n' && r != '\r' || r == 127 || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069
	}) && !strings.Contains(data, "PRIVATE KEY-----")
}

func writeSources(dir string, files []SourceFile) error {
	for _, file := range files {
		dest := filepath.Join(dir, filepath.FromSlash(file.Path))
		if os.MkdirAll(filepath.Dir(dest), 0700) != nil || writePrivate(dest, []byte(file.Content)) != nil {
			return workspaceFailure
		}
	}
	return nil
}

// Materialize only allowlisted files in a fresh directory, separate from the
// CLI process directory. Never run repository tools, hooks or generated code.
func (s State) startWorkspace(a Action, t *Task) (string, error) {
	if _, err := s.checkoutBinding(a); err != nil {
		return "", err
	}
	c, src := a.Checkout, a.Snapshot
	if src == nil || !revisionID.MatchString(src.Commit) || len(src.Files) != len(c.Paths) || len(a.Sources) != 1 || a.Sources[0].Key != c.Repository || s.Path == "" {
		return "", invalidCheckout
	}
	size := 0
	for i, file := range src.Files {
		size += len(file.Content)
		if size > maxSourceBytes || c.Paths[i] != file.Path || !sourceText(file.Content) {
			return "", unreadableSource
		}
	}
	dir, err := os.MkdirTemp(s.Path, ".workspace-")
	if err != nil {
		return "", workspaceFailure
	}
	if err = writeSources(filepath.Join(dir, "base"), src.Files); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	if t.Status != "waiting" {
		t.Workspace = &Workspace{CheckoutRequest: *c, Label: a.Sources[0].Group + "/" + a.Sources[0].Name, Commit: src.Commit}
	}
	return dir, nil
}

// One contiguous hunk per file keeps patch generation bounded even for
// adversarial inputs. Exclude unchanged edges except for three context lines.
func appendDiff(out *strings.Builder, name, old, newText string) {
	before, after := slices.Collect(strings.Lines(old)), slices.Collect(strings.Lines(newText))
	common := min(len(before), len(after))
	first, last := 0, 0
	for first < common && before[first] == after[first] {
		first++
	}
	for last < common-first && before[len(before)-1-last] == after[len(after)-1-last] {
		last++
	}
	start, end := max(0, first-3), max(0, last-3)
	offset := func(lines []string) int {
		if len(lines) == 0 {
			return 0
		}
		return start + 1
	}
	fmt.Fprintf(out, "diff --git a/%s b/%s\n--- a/%s\n+++ b/%s\n@@ -%d,%d +%d,%d @@\n", name, name, name, name, offset(before), len(before)-start-end, offset(after), len(after)-start-end)
	lines := func(prefix string, parts []string) {
		for _, l := range parts {
			out.WriteString(prefix)
			out.WriteString(l)
			if !strings.HasSuffix(l, "\n") {
				out.WriteString("\n\\ No newline at end of file\n")
			}
		}
	}
	lines(" ", before[start:first])
	lines("-", before[first:len(before)-last])
	lines("+", after[first:len(after)-last])
	lines(" ", before[len(before)-last:len(before)-end])
}
func (t Task) matchesReview(revision string) bool {
	if t.Workspace == nil {
		return t.Status == "review" && t.Code != "" && revision == t.revision()
	}
	return revision != "" && t.Status == "review" && t.Code != "" && t.Workspace.Revision == revision && t.patchRevision() == revision
}

func (t Task) revision() string {
	if t.Workspace != nil {
		return t.patchRevision()
	}
	return t.inputRevision([]any{t.ID, t.Title, t.Criteria, t.Output, t.Code})
}

func (t Task) patchRevision() string {
	w := t.Workspace
	return t.inputRevision([]any{t.ID, w.CheckoutRequest, w.Commit, w.Changed, t.Code})
}
func (t *Task) stagePatch(ctx context.Context, dir string, src *SourceSnapshot, files []SourceFile) error {
	if len(files) == 0 || len(files) > len(src.Files) {
		return invalidDraft
	}
	updates := map[string]string{}
	size := 0
	for _, file := range files {
		_, exists := updates[file.Path]
		size += len(file.Content)
		if size > maxSourceBytes || strings.TrimSpace(file.Content) == "" || exists || !slices.Contains(t.Workspace.Paths, file.Path) || !sourceText(file.Content) {
			return invalidDraft
		}
		updates[file.Path] = file.Content
	}
	var patch strings.Builder
	var changed []string
	candidate := slices.Clone(src.Files)
	for i, file := range src.Files {
		replacement, ok := updates[file.Path]
		if !ok || file.Content == replacement {
			continue
		}
		appendDiff(&patch, file.Path, file.Content, replacement)
		candidate[i].Content = replacement
		changed = append(changed, file.Path)
	}
	if len(changed) == 0 || len(encoded(patch.String())) > 96<<10 {
		return invalidDraft
	}
	if err := writeSources(filepath.Join(dir, "candidate"), candidate); err != nil {
		return err
	}
	t.Code = patch.String()
	t.Workspace.Changed = changed
	t.Workspace.Revision = t.patchRevision()
	var checked []SourceFile
	for _, f := range candidate {
		if slices.Contains(changed, f.Path) {
			checked = append(checked, f)
		}
	}
	t.Check = localCheck(ctx, *t, checked)
	return nil
}
