package relay

import (
	"context"
	"crypto/cipher"
	"database/sql"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	_ "github.com/lib/pq"
)

//go:embed records.sql
var recordDDL string

var incompatibleRecords = errors.New("This preview requires a fresh format 2 database and matching Hub data. Preserve existing volumes and use a separate installation.")
var recordConflict = errors.New("The runner board does not match the Hub record. Review project history before restoring a backup.")
var recordUnavailable = errors.New("Project storage unavailable. Check PostgreSQL and the matching Hub backup.")
var recordInvalid = errors.New("Project import paused. Check for missing boards, duplicate IDs and invalid feature links.")

type recordStore struct {
	db  *sql.DB
	org string
	key cipher.AEAD
}
type recordHead struct {
	ID       string
	Revision int64
	Checksum string
	Project  Project
}
type recordChange struct {
	WorkHash                               string        `json:",omitempty"`
	ProposalID, PlanDecision, ResponseHash string        `json:",omitempty"`
	Job, Worker                            string        `json:",omitempty"`
	CheckKey                               string        `json:",omitempty"`
	Profile                                *profileGrant `json:",omitempty"`
	GitSetting                             string        `json:",omitempty"`
	Generation                             int64
	StartedAt                              *time.Time
	FinishedAt                             *time.Time
	Operation                              string
	Actor                                  Actor
	TaskID, FeatureID                      string
}
type recordSummary struct {
	Project             Project
	Change              recordChange
	Passed, ReadyScopes int
}
type savedRecord struct {
	Board      board
	Evaluation *Evaluation
}
type recordEntry struct {
	Revision int64
	At       time.Time
	Checksum string
	recordSummary
}
type recordPage struct {
	Entries []recordEntry
	Older   bool
}
type recordPermit struct {
	Project string
	Base    int64
	Change  recordChange
}

func openRecords(ctx context.Context, h *hub, dsn string) error {
	file := filepath.Join(h.dir, "organization.id")
	data, err := os.ReadFile(file)
	fresh := os.IsNotExist(err)
	if fresh {
		data = []byte(token(32))
		if err = writePrivate(file, data); err != nil {
			return recordUnavailable
		}
	} else if err != nil || !hashPattern.Match(data) {
		return recordUnavailable
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return recordUnavailable
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	s := &recordStore{db: db, org: string(data), key: h.access.aead}
	defer func() {
		if h.records == nil {
			db.Close()
		}
	}()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return recordUnavailable
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, recordDDL); err != nil {
		return recordUnavailable
	}
	if _, err = os.Stat(filepath.Join(h.dir, "records.bound")); os.IsNotExist(err) {
		if _, err = tx.ExecContext(ctx, "INSERT INTO cude_installation(organization,format) VALUES ($1,2) ON CONFLICT DO NOTHING", s.org); err != nil {
			return recordUnavailable
		}
	}
	var format int
	if err := tx.QueryRowContext(ctx, "SELECT format FROM cude_installation").Scan(&format); err == nil && format != 2 {
		return incompatibleRecords
	}
	var org string
	if tx.QueryRowContext(ctx, "SELECT organization FROM cude_installation WHERE format=2").Scan(&org) != nil || org != s.org {
		return recordUnavailable
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO cude_organizations(organization, installation) VALUES($1,$1) ON CONFLICT DO NOTHING", org); err != nil || tx.Commit() != nil {
		return recordUnavailable
	}
	if writePrivate(filepath.Join(h.dir, "records.bound"), data) != nil {
		return recordUnavailable
	}
	if err = s.restore(ctx, h); err != nil {
		return err
	}
	if err = h.loadSchedule(ctx, s); err != nil {
		return err
	}
	h.records = s
	return nil
}

func (s *recordStore) centralID(local string) string { return digest(encoded([]string{s.org, local})) }

// Command permits are machine-scoped even though the project identity is global.
func (s *recordStore) projectID(machine, local string) string {
	return digest(encoded([]string{s.org, machine, local}))
}
func (s *recordStore) aad(id string, rev int64, sum, kind string) []byte {
	return []byte(fmt.Sprintf("cude records v1/%s/%s/%d/%s/%s", s.org, id, rev, sum, kind))
}
func (s *recordStore) seal(h recordHead, kind string, value any) []byte {
	return s.key.Seal(nil, nil, []byte(encoded(value)), s.aad(h.ID, h.Revision, h.Checksum, kind))
}
func (s *recordStore) read(h recordHead, kind string, raw []byte, value any) error {
	data, err := s.key.Open(nil, nil, raw, s.aad(h.ID, h.Revision, h.Checksum, kind))
	if err != nil || json.Unmarshal(data, value) != nil {
		return recordUnavailable
	}
	return nil
}

func (s *recordStore) restore(ctx context.Context, h *hub) error {
	rows, err := s.db.QueryContext(ctx, `SELECT p.machine,p.local_id,p.project,p.revision,r.checksum,r.summary
 FROM cude_projects p LEFT JOIN cude_revisions r USING(organization,project,revision) WHERE p.organization=$1 ORDER BY p.project`, s.org)
	if err != nil {
		return recordUnavailable
	}
	defer rows.Close()
	for rows.Next() {
		var machine, local string
		var head recordHead
		var raw []byte
		var summary recordSummary
		if rows.Scan(&machine, &local, &head.ID, &head.Revision, &head.Checksum, &raw) != nil || head.ID != s.centralID(local) || s.read(head, "summary", raw, &summary) != nil || summary.Project.ID != local {
			return recordUnavailable
		}
		m := h.machines[machine]
		if m == nil {
			continue
		}
		head.Project = summary.Project
		m.remember(head)
		m.State.Projects = append(m.State.Projects, head.Project)
	}
	if rows.Err() != nil {
		return recordUnavailable
	}
	return nil
}
func (m *machine) remember(head recordHead) {
	if m.heads == nil {
		m.heads = map[string]recordHead{}
	}
	m.heads[head.Project.ID] = head
}

// Store one immutable revision and advance its pointer under the same row lock.
// An already committed snapshot can be retried after a lost response.
func (s *recordStore) append(ctx context.Context, machine string, b board, base int64, change recordChange) (recordHead, error) {
	var head recordHead
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return head, recordUnavailable
	}
	defer tx.Rollback()
	head, err = s.appendRevision(ctx, tx, machine, b, base, change, false)
	if err == nil && tx.Commit() != nil {
		err = recordUnavailable
	}
	return head, err
}

func (s *recordStore) appendRevision(ctx context.Context, tx *sql.Tx, machine string, b board, base int64, change recordChange, scheduled bool) (recordHead, error) {
	head := recordHead{ID: s.centralID(b.Project.ID), Project: b.Project, Checksum: digest(encoded(b))}
	var err error
	if _, err = tx.ExecContext(ctx, `INSERT INTO cude_projects (organization,project,machine,local_id) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, s.org, head.ID, machine, b.Project.ID); err != nil {
		return head, recordUnavailable
	}
	var current int64
	if tx.QueryRowContext(ctx, "SELECT revision FROM cude_projects WHERE organization=$1 AND project=$2 AND machine=$3 FOR UPDATE", s.org, head.ID, machine).Scan(&current) != nil {
		return head, recordUnavailable
	}
	if current > 0 {
		var sum string
		if tx.QueryRowContext(ctx, "SELECT checksum FROM cude_revisions WHERE organization=$1 AND project=$2 AND revision=$3", s.org, head.ID, current).Scan(&sum) != nil {
			return head, recordUnavailable
		}
		if sum == head.Checksum {
			head.Revision = current
			old, err := s.snapshotFrom(ctx, tx, head)
			if err != nil {
				return head, err
			}
			head.Project.Stats = summarizeProject(old.Board.Plan, old.Board.Tasks, "")
			return head, nil
		}
	}
	if current != base {
		return head, recordConflict
	}
	if current > 0 {
		previous := head
		previous.Revision = current
		old, err := s.snapshotFrom(ctx, tx, previous)
		if err != nil {
			return head, err
		}
		checkMachine := machine
		if scheduled {
			checkMachine = change.Worker
		}
		if !old.Board.permitsDelivery(b, change, scheduled) || !old.Board.permitsKnowledge(b, change.Operation) || !old.Board.permitsGitSettings(b, change) || !old.Board.permitsProfiles(b, change) || !old.Board.permitsChecks(b, change, checkMachine) {
			return head, recordConflict
		}
	}
	if current == 0 && len(b.Plan.Profiles) > 0 && change.Operation != "import" {
		return head, recordConflict
	}
	if current == 0 && (b.Plan.Branching != "" || b.Plan.MergeAuthority != "") {
		return head, recordConflict
	}
	if !scheduled && (change.Operation == "runChecks" || change.Operation == "task" || change.Operation == "scanProfile") {
		if err := s.finishSlot(ctx, tx, machine, head.ID, &change); err != nil {
			return head, err
		}
	}
	head.Revision = current + 1
	eval := evaluate(b.Plan, b.Tasks)
	head.Project.Stats = summarizeProject(b.Plan, b.Tasks, time.Now().UTC().Format(time.RFC3339Nano))
	summary := recordSummary{head.Project, change, eval.Verified, eval.ReadyScopes}
	raw := s.seal(head, "snapshot", savedRecord{b, eval})
	if _, err = tx.ExecContext(ctx, `INSERT INTO cude_revisions(organization,project,revision,checksum,summary,snapshot,scheduled) VALUES($1,$2,$3,$4,$5,$6,$7)`, s.org, head.ID, head.Revision, head.Checksum, s.seal(head, "summary", summary), raw, scheduled); err != nil {
		return head, recordUnavailable
	}
	if _, err = tx.ExecContext(ctx, "UPDATE cude_projects SET revision=$3 WHERE organization=$1 AND project=$2", s.org, head.ID, head.Revision); err != nil {
		return head, recordUnavailable
	}
	return head, nil
}

type recordReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s *recordStore) snapshotFrom(ctx context.Context, q recordReader, head recordHead) (savedRecord, error) {
	var raw []byte
	var v savedRecord
	err := q.QueryRowContext(ctx, "SELECT checksum,snapshot FROM cude_revisions WHERE organization=$1 AND project=$2 AND revision=$3", s.org, head.ID, head.Revision).Scan(&head.Checksum, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return v, recordInvalid
	}
	if err != nil || s.read(head, "snapshot", raw, &v) != nil || digest(encoded(v.Board)) != head.Checksum || v.Board.Project.ID != head.Project.ID || v.Evaluation == nil {
		return v, recordUnavailable
	}
	return v, nil
}

func (s *recordStore) page(ctx context.Context, head recordHead, before int64) (recordPage, error) {
	page := recordPage{Entries: []recordEntry{}}
	if before == 0 {
		before = head.Revision + 1
	}
	rows, err := s.db.QueryContext(ctx, `SELECT revision,recorded_at,checksum,summary FROM cude_revisions WHERE organization=$1 AND project=$2 AND revision<$3 ORDER BY revision DESC LIMIT 31`, s.org, head.ID, before)
	if err != nil {
		return page, recordUnavailable
	}
	defer rows.Close()
	for rows.Next() {
		if len(page.Entries) == 30 {
			page.Older = true
			break
		}
		var entry recordEntry
		var entryData []byte
		if rows.Scan(&entry.Revision, &entry.At, &entry.Checksum, &entryData) != nil {
			return page, recordUnavailable
		}
		head.Revision, head.Checksum = entry.Revision, entry.Checksum
		if s.read(head, "summary", entryData, &entry.recordSummary) != nil || entry.Project.ID != head.Project.ID {
			return page, recordUnavailable
		}
		page.Entries = append(page.Entries, entry)
	}
	if rows.Err() != nil {
		return page, recordUnavailable
	}
	return page, nil
}

func (s *recordStore) authorize(ctx context.Context, m *machine, a *Action, actor Actor) error {
	if a.PlanID == "" || a.Op == "open" || a.Op == "new" || a.Op == "refresh" || a.Op == "verify" || cliAction(a.Op) {
		return nil
	}
	id := s.projectID(m.State.ID, a.PlanID)
	p := recordPermit{id, m.heads[a.PlanID].Revision, recordChange{Operation: a.Op, Actor: actor, TaskID: a.TaskID, FeatureID: a.FeatureID}}
	if a.Op == "saveFeature" && a.Draft != nil && a.Draft.Work != nil {
		p.Change.WorkHash = digest(encoded(a.Draft.normalized()))
	}
	if a.Op == "resolveBlock" {
		if actor.Role != adminRole || p.Base == 0 || m.State.resolveBlock(*a) != nil {
			return versionConflict
		}
		p.Change.ResponseHash = digest(responseText(a.Text))
	}
	if a.Op == "decidePlan" {
		if actor.Role != adminRole || p.Base == 0 || m.State.validateFeature(*a) != nil {
			return versionConflict
		}
		p.Change.ProposalID, p.Change.PlanDecision = a.Manifest, a.Choice
	}
	if gitSetting(a.Op) {
		if actor.Role != adminRole || p.Base == 0 || !validGitSetting(a.Op, a.Choice) {
			return versionConflict
		}
		p.Change.GitSetting = a.Choice
	}
	if a.Op == "runChecks" {
		if p.Base == 0 || a.checkoutFingerprint == "" {
			return versionConflict
		}
		p.Change.CheckKey = a.checkoutFingerprint
		if err := s.reserveSlot(ctx, m.State.ID, s.centralID(a.PlanID), &p.Change); err != nil {
			return err
		}
	}
	if profileAction(a.Op) {
		if p.Base == 0 || m.State.validateProfile(*a) != nil {
			return versionConflict
		}
		q := a.Profile
		grant := &profileGrant{Repository: q.Repository, Branch: q.Branch, WithQA: q.WithQA}
		if a.Op == "saveProfile" {
			if actor.Role != adminRole {
				return versionConflict
			}
			grant.PolicyHash = digest(encoded(q.Policy))
		} else {
			if a.Snapshot == nil || !revisionID.MatchString(a.Snapshot.Commit) {
				return versionConflict
			}
			grant.Commit = a.Snapshot.Commit
			if err := s.reserveSlot(ctx, m.State.ID, s.centralID(a.PlanID), &p.Change); err != nil {
				return err
			}
		}
		p.Change.Profile = grant
	}
	if a.Op == "task" {
		if p.Base == 0 || m.State.Current.ID != a.PlanID || a.TaskID == "" {
			return versionConflict
		}
		if err := s.reserveSlot(ctx, m.State.ID, s.centralID(a.PlanID), &p.Change); err != nil {
			return err
		}
	}
	a.RecordPermit = base64.RawURLEncoding.EncodeToString(s.key.Seal(nil, nil, []byte(encoded(p)), s.aad(id, 0, "", "permit")))
	return nil
}
func (s *recordStore) permission(id, permit string) (recordPermit, bool) {
	var p recordPermit
	raw, err := base64.RawURLEncoding.DecodeString(permit)
	if err != nil {
		return p, false
	}
	raw, err = s.key.Open(nil, nil, raw, s.aad(id, 0, "", "permit"))
	return p, err == nil && json.Unmarshal(raw, &p) == nil && p.Project == id
}

func validateBoard(b board) error {
	if b.Plan == nil || !repoSegment.MatchString(b.Project.ID) || b.Plan.ID != b.Project.ID || b.Project.Name == "" || len(b.Tasks) > 30 || len(b.Plan.Features) > 100 {
		return recordInvalid
	}
	if b.Plan.workGraph(b.Tasks) != nil || !b.Plan.validCheckHistory() || !b.Plan.validProfiles() || !b.Plan.validGitPolicy() || validateGraph(b.Tasks) != nil || !b.validKnowledge() {
		return recordInvalid
	}
	tasks := map[string]bool{}
	for _, t := range b.Tasks {
		if t.ID == "" || tasks[t.ID] {
			return recordInvalid
		}
		tasks[t.ID] = true
	}
	owned := map[string]bool{}
	features := map[string]bool{}
	for _, f := range b.Plan.Features {
		if !f.validWork(b.Plan) || !f.validDecision(b.Tasks) {
			return recordInvalid
		}
		if f.ID == "" || features[f.ID] || len(f.Changes) != len(f.Evidence) || len(f.Changes) > maxChanges || f.Confirmed && !f.ready(b.Tasks) {
			return recordInvalid
		}
		features[f.ID] = true
		for _, id := range f.TaskIDs {
			if !tasks[id] || owned[id] || f.kind() == "research" && jobTask(b.Tasks, id).Output == "" {
				return recordInvalid
			}
			owned[id] = true
		}
		seen := map[string]bool{}
		for i, c := range f.Changes {
			if !validChangeRef(c) || seen[c.key()] || f.Evidence[i] != nil && !f.Evidence[i].valid() {
				return recordInvalid
			}
			seen[c.key()] = true
		}
		for key, ids := range f.Links {
			if !seen[key] || len(ids) == 0 {
				return recordInvalid
			}
			for i, id := range ids {
				if !slices.Contains(f.TaskIDs, id) || slices.Contains(ids[:i], id) {
					return recordInvalid
				}
			}
		}
		for i, key := range f.FinalChanges {
			if !seen[key] || slices.Contains(f.FinalChanges[:i], key) {
				return recordInvalid
			}
		}
	}
	return nil
}

// Project status belongs to the registry. Exclude timestamps, machine metadata,
// provider sessions and transient display fields from the board checksum.
func canonicalBoard(b board, p Project) board {
	p.Stats = nil
	b.Project = p
	b.Tasks = slices.Clone(b.Tasks)
	for i := range b.Tasks {
		b.Tasks[i].DraftRevision = ""
		b.Tasks[i].DependencyReady = false
	}
	return b
}
func (s *recordStore) commitBoard(ctx context.Context, m *machine, st State, b board) error {
	p := st.registeredProject(b.Project.ID)
	if p == nil || b.Project.Name != p.Name || b.Project.Goal != p.Goal {
		return recordInvalid
	}
	b = canonicalBoard(b, *p)
	if err := validateBoard(b); err != nil {
		return err
	}
	prev, exists := m.heads[p.ID]
	if exists && prev.Checksum == digest(encoded(b)) {
		return nil
	}
	permit, ok := s.permission(s.projectID(st.ID, p.ID), st.RecordPermit)
	if !ok {
		if exists {
			return recordConflict
		}
		permit = recordPermit{Change: recordChange{Operation: "import", Actor: Actor{ID: "system", Name: "System", Method: "System"}}}
	}
	if permit.Base != prev.Revision {
		return recordConflict
	}
	head, err := s.append(ctx, st.ID, b, permit.Base, permit.Change)
	if err == nil {
		m.remember(head)
	}
	return err
}

// Only idle, completed boards can advance a revision. Ask for at most one
// missing inactive board per poll so large installations stay within the limit.
func (s *recordStore) reconcile(ctx context.Context, m *machine, st State) (string, error) {
	if !st.SupportsRecords || !st.SupportsEvaluation {
		return "", errors.New("Update Cude Runner to use Hub project history.")
	}
	if st.Busy != "" {
		return "", nil
	}
	ids := map[string]bool{}
	for _, p := range st.Projects {
		if !repoSegment.MatchString(p.ID) || ids[p.ID] {
			return "", recordInvalid
		}
		ids[p.ID] = true
	}
	for id := range m.heads {
		if !ids[id] {
			return "", recordConflict
		}
	}
	if st.Phase == "active" {
		if err := s.commitBoard(ctx, m, st, board{st.LegacyRoutes, st.Ideas, st.Plan, st.Tasks, st.Current}); err != nil {
			return "", err
		}
	}
	if st.Transfer != nil {
		if m.fetch == "" || st.Transfer.Project.ID != m.fetch {
			return "", recordInvalid
		}
		if err := s.commitBoard(ctx, m, st, *st.Transfer); err != nil {
			return "", err
		}
	}
	for _, p := range st.Projects {
		head, ok := m.heads[p.ID]
		if !ok || p.Archived != head.Project.Archived || p.Canceled != head.Project.Canceled || p.Name != head.Project.Name || p.Goal != head.Project.Goal {
			return p.ID, nil
		}
	}
	return "", nil
}

type recordRef struct {
	ID       string
	Revision int64
}

func (m *machine) projectIndex() {
	m.Records = map[string]recordRef{}
	m.State.Projects = slices.Clone(m.State.Projects)
	for id, head := range m.heads {
		m.Records[id] = recordRef{head.ID, head.Revision}
		p := m.State.registeredProject(id)
		if p == nil {
			m.State.Projects = append(m.State.Projects, head.Project)
		} else if m.RecordProblem != "" {
			*p = head.Project
		}
	}
}

func (r *runner) transfer(id string) *board {
	var b board
	if !repoSegment.MatchString(id) || r.state.registeredProject(id) == nil {
		return &b
	}
	data, err := os.ReadFile(filepath.Join(r.o.Dir, "projects", id, "board.json"))
	if err != nil || len(data) > 10<<20 || json.Unmarshal(data, &b) != nil || b.Project.ID != id {
		return &board{}
	}
	return &b
}

func (h *hub) storageHealthy(parent context.Context) bool {
	if h.records == nil {
		return true
	}
	ctx, cancel := context.WithTimeout(parent, time.Second)
	defer cancel()
	return h.records.db.PingContext(ctx) == nil
}

// Keep the original bytes, including fields this version may no longer decode.
// A retry can reuse a matching backup, but must never overwrite a different one.
func (r *runner) backupLegacyBoards(id string, st State, original []byte) error {
	save := func(path string, data []byte) error {
		dest := path + ".pre-0.14"
		if old, err := os.ReadFile(dest); err == nil {
			if string(old) != string(data) {
				return errors.New("pre-upgrade backup differs from the original. Check the runner data directory")
			}
			return nil
		} else if !os.IsNotExist(err) {
			return err
		}
		return writePrivate(dest, data)
	}
	if err := save(r.stateFile(id), original); err != nil {
		return err
	}
	for _, project := range st.Projects {
		if !repoSegment.MatchString(project.ID) {
			return recordInvalid
		}
		path := filepath.Join(r.o.Dir, "projects", project.ID, "board.json")
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := save(path, data); err != nil {
			return err
		}
	}
	return nil
}
