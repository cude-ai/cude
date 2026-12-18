package relay

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

type registeredMachine struct{ ID, Name, Platform string }

var hashPattern = regexp.MustCompile("^[a-f0-9]{64}$")

// Keep only display metadata across restarts. Auth and task state come from a fresh poll.
func (h *hub) restoreRegistry() error {
	entries, err := os.ReadDir(filepath.Join(h.dir, "registry"))
	if err != nil {
		return err
	}
	for _, entry := range entries {
		hash := entry.Name()
		if !hashPattern.MatchString(hash) || !entry.Type().IsRegular() {
			continue
		}
		if h.revoked(hash) {
			return errors.New("Revoked machine registration restored.")
		}
		data, err := readProtected(filepath.Join(h.dir, "registry", hash))
		if err != nil {
			return err
		}
		if string(data) == "registered\n" {
			continue
		}
		var info registeredMachine
		if json.Unmarshal(data, &info) != nil || info.ID != hash[:16] {
			return errors.New("Invalid machine registration.")
		}
		h.machines[info.ID] = &machine{State: State{ID: info.ID, Name: info.Name, Platform: info.Platform, Engines: []Runtime{}, Models: []Model{}, Scope: "Waiting for the runner to reconnect."}, hash: hash}
	}
	return nil
}

func (h *hub) recordMachine(hash string, s State) error {
	info := registeredMachine{s.ID, s.Name, s.Platform}
	return writePrivate(filepath.Join(h.dir, "registry", hash), []byte(encoded(info)))
}

func (h *hub) revoke(id string) error {
	m := h.machines[id]
	if m == nil || !hashPattern.MatchString(m.hash) || m.hash[:16] != id {
		return errors.New("Unknown machine.")
	}
	if m.next != nil || m.State.Busy != "" {
		return errors.New("Wait for the current operation to finish.")
	}
	if err := os.Rename(filepath.Join(h.dir, "registry", m.hash), filepath.Join(h.dir, "registry", "revoked-"+m.hash)); err != nil {
		return errors.New("Could not remove the registration.")
	}
	delete(h.machines, id)
	h.bots.drop(func(k botScope) bool { return k.Machine == id })
	return nil
}

// A retired credential cannot be paired again, including after a restart or
// into a different organization. Only its digest identifies the old key.
func (h *hub) revoked(hash string) bool {
	_, err := os.Lstat(filepath.Join(h.dir, "registry", "revoked-"+hash))
	return !os.IsNotExist(err)
}

func (h *hub) pendingAllowed(m *machine, s State) bool {
	if !h.access.current(m.nextActor) || !h.access.workGrant(m.nextActor, m.nextClient) {
		return false
	}
	if h.schedule != nil && !h.schedule.policy.permitsDirect(m.nextActor.ID, s, *m.next) {
		return false
	}
	return true
}
