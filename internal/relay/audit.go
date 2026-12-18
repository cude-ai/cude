package relay

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

const auditLimit = 500

// The AEAD-protected identity store holds the retained events and both
// endpoints of the chain. Operators can compare a separately saved head.
// Restoring an entire valid older store needs external evidence to detect.
type auditChain struct {
	Total        uint64
	Anchor, Head string
}

func auditStep(previous string, seq uint64, e Event) string {
	return digest(encoded([]any{"cude hub event v1", previous, seq, e}))
}

func (a *auditChain) verify(events []Event, prior string) (bool, string) {
	if a == nil {
		return len(events) <= auditLimit, "unavailable"
	}
	if !hashPattern.MatchString(a.Anchor) || a.Total == 0 || uint64(len(events)) != min(a.Total, uint64(auditLimit)) {
		return false, ""
	}
	sum := a.Anchor
	seq := a.Total - uint64(len(events))
	match := ""
	if prior != "" {
		match = "unmatched"
		if seq > 0 && equal(sum, prior) {
			match = "earlier"
		}
	}
	for i := len(events) - 1; i >= 0; i-- {
		seq++
		sum = auditStep(sum, seq, events[i])
		if equal(sum, prior) {
			match = "earlier"
		}
	}
	if equal(prior, a.Head) {
		match = "current"
	}
	return equal(sum, a.Head), match
}

func (f *accessFile) appendEvent(e Event) {
	var c auditChain
	if f.Chain == nil {
		c.Anchor = digest(token(32))
		c.Head = c.Anchor
		for i := len(f.Events) - 1; i >= 0; i-- {
			c.Total++
			c.Head = auditStep(c.Head, c.Total, f.Events[i])
		}
	} else {
		c = *f.Chain
	}
	c.Total++
	c.Head = auditStep(c.Head, c.Total, e)
	f.Events = append([]Event{e}, f.Events...)
	if len(f.Events) > auditLimit {
		c.Anchor = auditStep(c.Anchor, c.Total-auditLimit, f.Events[auditLimit])
		f.Events = f.Events[:auditLimit]
	}
	f.Chain = &c
}

// Detect lost files or replacement since startup before overwriting evidence.
func (a *accessStore) unchanged() bool {
	raw, err := readProtected(filepath.Join(a.dir, "identity.bin"))
	if a.fileDigest == "" {
		return os.IsNotExist(err)
	}
	return err == nil && equal(digest(string(raw)), a.fileDigest)
}

func auditLabel(text string) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return ' '
		}
		return r
	}, text)
	if len(text) > 512 {
		r := []rune(text)
		if len(r) > 512 {
			return string(r[:512])
		}
	}
	return text
}

func (a *accessStore) auditHTTP(w http.ResponseWriter, r *http.Request, person Actor, d *json.Decoder) {
	var in struct{ Checkpoint string }
	if !person.mayConfigure() {
		w.WriteHeader(403)
		return
	}
	if d.Decode(&in) != nil || in.Checkpoint != "" && !hashPattern.MatchString(in.Checkpoint) {
		w.WriteHeader(400)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.currentLocked(person) {
		w.WriteHeader(403)
		return
	}
	c := a.data.Chain
	ok, match := c.verify(a.data.Events, in.Checkpoint)
	if !ok || !a.unchanged() {
		accessError(w, "Audit verification failed. Preserve the Hub data and check the matching backup.")
		return
	}
	out := fields{"Comparison": match, "Events": a.data.Events, "Limit": auditLimit, "Ready": c != nil}
	if c != nil {
		out["Total"] = c.Total
		out["Head"] = c.Head
	}
	json.NewEncoder(w).Encode(out)
}
