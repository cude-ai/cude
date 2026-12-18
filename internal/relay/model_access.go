package relay

import (
	"context"
	"errors"
	"time"
)

// Model IDs address a local catalog entry, never arbitrary command flags.
func (s State) probeProfile(a Action) (Model, error) {
	m, ok := s.model(a.ModelID)
	if !ok || !s.SupportsModelChecks || a.Op != "verify" || m.Engine != a.Choice || !knownTool(m.Engine) {
		return Model{}, versionConflict
	}
	return m, nil
}

func (r *runner) checkModel(ctx context.Context, a Action) error {
	s := &r.state
	model, err := s.probeProfile(a)
	if err != nil {
		return err
	}
	r.stage("Testing model access · " + model.Label)
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	err = withSession(ctx, r.o.Dir, model.Engine, func(client session) error {
		client.profile = model
		var reply struct{ Ready bool }
		if e := client.ask(ctx, `Model access test only. Reply {"ready":true}.`, &reply); e != nil {
			return e
		}
		if !reply.Ready {
			return invalidReply
		}
		return nil
	})
	if s.Checked == nil {
		s.Checked = map[string]Status{}
	}
	status := providerFailureKind(err)
	switch {
	case err == nil:
		s.auth(model.Engine, "ok")
		status = "ok"
	case errors.Is(err, loginFailed):
		s.auth(model.Engine, "login")
	case status == "":
		status = "unknown"
	}
	s.Checked[model.ID] = Status{status, time.Now().UTC().Format(time.RFC3339Nano)}
	return err
}
