package hostruntime

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
)

const (
	ttl          = 15 * time.Minute
	maxSessions  = 4096
	maxDrafts    = 1024
	maxRequests  = 65536
	commandLimit = 8 * 1024 * 1024
	runTimeout   = 15 * time.Second
)

type option struct {
	Label       string `json:"label"`
	Description string `json:"description"`
}

// question is one approval question: one per draft item, with the options
// Decline, Revise and a draft-unique Publish label.
type question struct {
	Header   string
	Question string
	Options  []option
}

type questions struct {
	Questions []question `json:"questions"`
}

type session struct {
	deleted bool
	staging bool
	current string
}

type draft struct {
	id        string
	sessionID string
	expiresAt int64
	invalid   bool
	items     []*Item
	question  questions
	batches   []*batch
	answered  bool
}

// Service is one runtime server's draft state for one provider. It is not
// safe for concurrent use: the server serializes every call into it.
type Service struct {
	provider   Provider
	dialect    Dialect
	configPath string
	now        func() int64 // milliseconds; the harness clock
	sessions   map[string]*session
	drafts     []*draft // staging order, bounded by maxDrafts
	requests   map[string]bool
	disposed   bool
}

// NewService binds a provider to the selected config for one harness's
// question dialect. now is the harness clock in milliseconds.
func NewService(p Provider, dialect Dialect, configPath string, now func() int64) (*Service, error) {
	if p == nil || now == nil || !pathOK(configPath) {
		return nil, errors.New("runner and bound absolute configPath are required")
	}
	return &Service{
		provider: p, dialect: dialect, configPath: configPath, now: now, sessions: map[string]*session{},
		requests: map[string]bool{},
	}, nil
}

// pathOK checks an absolute, normalized path without glob or control characters.
func pathOK(v string) bool {
	if !filepath.IsAbs(v) || strings.ContainsAny(v, "*?") {
		return false
	}
	for _, c := range v {
		if c < 0x20 || c == 0x7f {
			return false
		}
	}
	clean := path.Clean(v)
	return clean == v || (clean != "/" && clean+"/" == v)
}

func uuid() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func (s *Service) label() string { return s.provider.Label() }

func (s *Service) expire() {
	now := s.now()
	for _, d := range s.drafts {
		if now >= d.expiresAt {
			d.answered = true
			for _, i := range d.items {
				if i.Status == "pending" || i.Status == "approved" {
					i.Status = "expired"
				}
			}
		}
	}
}

func (s *Service) invalidate(d *draft) {
	d.invalid = true
	d.answered = true
	for _, i := range d.items {
		if i.Status == "pending" || i.Status == "approved" {
			i.Status = "invalidated"
		}
	}
}

func (s *Service) draftByID(id string) *draft {
	for _, d := range s.drafts {
		if d.id == id {
			return d
		}
	}
	return nil
}

func liveContextError(reason, detail string) error {
	return fmt.Errorf("[%s] %s; use a live harness session and retry the tool invocation", reason, detail)
}

func (s *Service) guard(c Call) (*session, error) {
	if c.Err() != nil {
		return nil, liveContextError("invocation_cancelled", "tool invocation was aborted; start a new invocation")
	}
	if s.disposed {
		return nil, fmt.Errorf("[runtime_disposed] %s runtime disposed; start a new harness session and stage a new draft", s.label())
	}
	s.expire()
	sess := s.sessions[c.SessionID()]
	if sess == nil {
		if len(s.sessions) >= maxSessions {
			return nil, fmt.Errorf("%s session capacity reached", s.label())
		}
		sess = &session{}
		s.sessions[c.SessionID()] = sess
	}
	if sess.deleted {
		return nil, fmt.Errorf("[session_deleted] %s session ended; start a new harness session and stage a new draft", s.label())
	}
	return sess, nil
}

func (s *Service) live(c Call, d *draft) error {
	sess, err := s.guard(c)
	if err != nil {
		return err
	}
	if d != nil && (d.invalid || sess.current != d.id || s.now() >= d.expiresAt) {
		return errors.New("draft invalidated or expired")
	}
	return nil
}

// transport binds a Call to the core's command guard.
type transport struct {
	s *Service
	c Call
}

func (t transport) Run(argv []string, stdin *string) (string, error) {
	if _, err := t.s.guard(t.c); err != nil {
		return "", err
	}
	if stdin == nil {
		if cli := t.s.provider.CLI(); len(argv) >= len(cli) && slices.Equal(argv[:len(cli)], cli) {
			t.c.Progress("Reading " + t.s.label())
		} else {
			t.c.Progress("Checking workspace")
		}
	}
	if _, err := t.s.guard(t.c); err != nil {
		return "", err
	}
	out, err := t.c.Run(argv, stdin, runTimeout)
	if _, gerr := t.s.guard(t.c); gerr != nil {
		return "", gerr
	}
	if err != nil {
		return "", err
	}
	if len(out) > commandLimit {
		return "", errors.New("command output exceeded limit")
	}
	return out, nil
}

// --- arguments ------------------------------------------------------------

func exactKeys(v any, keys ...string) (map[string]any, error) {
	m, ok := record(v)
	if !ok || len(m) != len(keys) {
		return nil, errors.New("invalid arguments")
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			return nil, errors.New("invalid arguments")
		}
	}
	return m, nil
}

func blank(s string) bool {
	return strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r == '\uFEFF' }) == ""
}

func (s *Service) inputItems(args any) ([]InputItem, error) {
	m, err := exactKeys(args, "items")
	if err != nil {
		return nil, err
	}
	list, ok := m["items"].([]any)
	if !ok || len(list) == 0 || len(list) > 10 {
		return nil, errors.New("draft requires 1–10 items")
	}
	total := 0
	items := make([]InputItem, 0, len(list))
	for _, raw := range list {
		v, err := exactKeys(raw, "kind", "url", "body", "baseOID", "headOID", "reviewEvent")
		if err != nil {
			return nil, err
		}
		kind, _ := text(v["kind"])
		if kind != KindIssueComment && kind != KindPRComment && kind != KindPRReview {
			return nil, errors.New("unsupported operation")
		}
		url, _ := text(v["url"])
		if _, ok := text(v["url"]); !ok {
			return nil, fmt.Errorf("invalid %s URL", s.label())
		}
		t, err := s.provider.ParseTarget(url)
		if err != nil {
			return nil, err
		}
		body, ok := text(v["body"])
		if !ok || blank(body) || byteLen(body) > 8192 || strings.Contains(body, "\x00") {
			return nil, errors.New("body must contain 1–8192 UTF-8 bytes")
		}
		base, ok1 := text(v["baseOID"])
		head, ok2 := text(v["headOID"])
		event, ok3 := text(v["reviewEvent"])
		if !ok1 || !ok2 || !ok3 {
			return nil, errors.New("invalid review fields")
		}
		in := InputItem{Kind: kind, URL: url, Body: body, BaseOID: base, HeadOID: head, ReviewEvent: event}
		if err := s.provider.ValidateItem(in, t); err != nil {
			return nil, err
		}
		total += byteLen(body)
		items = append(items, in)
	}
	if total > 32768 {
		return nil, errors.New("batch bodies exceed 32 KiB")
	}
	return items, nil
}

// --- scope and snapshots --------------------------------------------------

type source struct{ alias, path string }

// orderedObject decodes a JSON object keeping key order.
func orderedObject(raw json.RawMessage) ([]source, bool) {
	d := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return nil, false
	}
	var out []source
	for d.More() {
		tok, err := d.Token()
		if err != nil {
			return nil, false
		}
		key, _ := tok.(string)
		var v any
		if err := d.Decode(&v); err != nil {
			return nil, false
		}
		p, _ := v.(string)
		out = append(out, source{key, p})
	}
	return out, true
}

func (s *Service) scope(x Transport) ([]Repo, error) {
	raw, err := x.Run([]string{"homonto", "workspace", "inspect", "--json", "--config", s.configPath}, nil)
	if err != nil {
		return nil, err
	}
	var v struct {
		SchemaVersion json.RawMessage `json:"schema_version"`
		ConfigPath    any             `json:"config_path"`
		ConfigRoot    any             `json:"config_root"`
		Repos         json.RawMessage `json:"repos"`
	}
	bad := errors.New("invalid workspace inspect contract")
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return nil, bad
	}
	version := strings.TrimSpace(string(v.SchemaVersion))
	sources, ok := orderedObject(v.Repos)
	if (version != "0" && version != "1" && version != "2") || v.ConfigPath != s.configPath || v.ConfigRoot != filepath.Dir(s.configPath) || !ok {
		return nil, bad
	}
	if version != "2" {
		sources = append(sources, source{"config root", filepath.Dir(s.configPath)})
	}
	seen := map[string]bool{}
	for _, src := range sources {
		if !pathOK(src.path) || seen[src.path] {
			return nil, errors.New("invalid or empty declared source scope")
		}
		seen[src.path] = true
	}
	if len(sources) == 0 || len(sources) > 64 {
		return nil, errors.New("invalid or empty declared source scope")
	}
	var result []Repo
	for _, src := range sources {
		remote, err := x.Run([]string{"git", "-C", src.path, "remote", "get-url", "origin"}, nil)
		var host, name string
		if err == nil {
			host, name, err = s.provider.Origin(remote)
		}
		if err != nil {
			return nil, fmt.Errorf("source %s: origin validation failed", src.alias)
		}
		r, err := s.provider.Repository(x, host, name)
		if err != nil {
			return nil, fmt.Errorf("source %s: repository identity validation failed", src.alias)
		}
		if slices.ContainsFunc(result, func(o Repo) bool { return o.Host == r.Host && o.ID == r.ID }) {
			return nil, errors.New("ambiguous repository aliases")
		}
		result = append(result, r)
	}
	return result, nil
}

func (s *Service) snapshot(x Transport, t Target) (Snapshot, error) {
	allowed, err := s.scope(x)
	if err != nil {
		return Snapshot{}, err
	}
	if !slices.ContainsFunc(allowed, func(r Repo) bool { return r.Host == t.Host }) {
		return Snapshot{}, errors.New("target host is outside selected source scope")
	}
	r, err := s.provider.Repository(x, t.Host, t.Repo)
	if err != nil {
		return Snapshot{}, err
	}
	matches := 0
	for _, a := range allowed {
		if a.Host == r.Host && a.ID == r.ID {
			matches++
		}
	}
	if matches != 1 {
		return Snapshot{}, errors.New("target is outside selected source scope")
	}
	actor, err := s.provider.Actor(x, t.Host)
	if err != nil {
		return Snapshot{}, err
	}
	snap, err := s.provider.Destination(x, t, r)
	if err != nil {
		return Snapshot{}, err
	}
	snap.Repo, snap.Actor = r, actor
	return snap, nil
}

// --- views ----------------------------------------------------------------

type preview struct {
	Repository Repo   `json:"repository"`
	Actor      Actor  `json:"actor"`
	Body       string `json:"body"`
	BaseOID    string `json:"baseOID"`
	HeadOID    string `json:"headOID"`
}

type itemView struct {
	ItemID string `json:"itemID"`
	Kind   string `json:"kind"`
	URL    string `json:"url"`
	*preview
	ReviewEvent string   `json:"reviewEvent"`
	Status      string   `json:"status"`
	Receipt     *Receipt `json:"receipt,omitempty"`
	Reason      string   `json:"reason,omitempty"`
}

type draftView struct {
	DraftID   string            `json:"draftID"`
	ExpiresAt int64             `json:"expiresAt"`
	Items     []itemView        `json:"items"`
	Question  any               `json:"question,omitempty"`
	Batches   []claudeQuestions `json:"questionBatches,omitempty"`
}

func marshal(v any, indent bool) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if indent {
		e.SetIndent("", "  ")
	}
	_ = e.Encode(v)
	return strings.TrimSuffix(b.String(), "\n")
}

// Publish returns outcomes only. Draft and status add the full preview and
// native approval arguments, which can repeat an entire batch of bodies.
func (s *Service) outcomes(d *draft) draftView {
	s.expire()
	items := make([]itemView, len(d.items))
	for n, i := range d.items {
		items[n] = itemView{
			ItemID: i.ItemID, Kind: i.Kind, URL: i.Target.URL, ReviewEvent: i.ReviewEvent,
			Status: i.Status, Receipt: i.Receipt, Reason: i.Reason,
		}
	}
	return draftView{DraftID: d.id, ExpiresAt: d.expiresAt, Items: items}
}

func (s *Service) view(d *draft) string {
	v := s.outcomes(d)
	for n, i := range d.items {
		v.Items[n].preview = &preview{i.Snapshot.Repo, i.Snapshot.Actor, i.Body, i.BaseOID, i.HeadOID}
	}
	switch s.dialect {
	case DialectOpenCode:
		v.Question = openCodeQuestionsOf(d)
	case DialectAntigravity, DialectGeneric:
		v.Question = antigravityQuestionsOf(d)
	default:
		v.Batches = questionBatches(d)
		v.Question = v.Batches[0]
	}
	return marshal(v, false)
}

func (s *Service) get(c Call, args any) (*draft, error) {
	if _, err := s.guard(c); err != nil {
		return nil, err
	}
	m, err := exactKeys(args, "draftID")
	if err != nil {
		return nil, err
	}
	id, ok := text(m["draftID"])
	if !ok {
		return nil, errors.New("draftID required")
	}
	d := s.draftByID(id)
	if d == nil || d.sessionID != c.SessionID() {
		return nil, errors.New("unknown draft for this session")
	}
	return d, nil
}

// --- tools ----------------------------------------------------------------

// Status returns a draft's statuses, exact preview and question arguments.
func (s *Service) Status(c Call, args any) (string, error) {
	d, err := s.get(c, args)
	if err != nil {
		return "", err
	}
	return s.view(d), nil
}

// SessionDeleted invalidates an ended session's drafts, or remembers the end
// of a session not yet seen.
func (s *Service) SessionDeleted(sessionID string) {
	s.expire()
	if s.disposed || sessionID == "" {
		return
	}
	if sess := s.sessions[sessionID]; sess != nil {
		sess.deleted = true
		for _, d := range s.drafts {
			if d.sessionID == sessionID {
				s.invalidate(d)
			}
		}
	} else if len(s.sessions) < maxSessions {
		s.sessions[sessionID] = &session{deleted: true}
	}
}

// Dispose invalidates every draft; later calls fail closed.
func (s *Service) Dispose() {
	if s.disposed {
		return
	}
	s.disposed = true
	for _, d := range s.drafts {
		s.invalidate(d)
	}
}

// DraftContext summarizes a session's drafts for model context.
func (s *Service) DraftContext(sessionID string) string {
	s.expire()
	if sess := s.sessions[sessionID]; s.disposed || (sess != nil && sess.deleted) {
		return s.label() + " drafts: disposed"
	}
	type item struct {
		ItemID string `json:"itemID"`
		Status string `json:"status"`
	}
	type entry struct {
		DraftID string `json:"draftID"`
		Items   []item `json:"items"`
	}
	drafts := []entry{}
	for _, d := range s.drafts {
		if d.sessionID != sessionID {
			continue
		}
		e := entry{DraftID: d.id, Items: []item{}}
		for _, i := range d.items {
			e.Items = append(e.Items, item{i.ItemID, i.Status})
		}
		drafts = append(drafts, e)
	}
	return marshal(struct {
		Drafts []entry `json:"drafts"`
	}{drafts}, false)
}

// Tool returns the handler for one of this provider's tool names.
func (s *Service) Tool(name string) func(Call, any) (string, error) {
	prefix := "homonto_" + s.provider.ID() + "_"
	if !strings.HasPrefix(name, prefix) {
		return nil
	}
	switch strings.TrimPrefix(name, prefix) {
	case "draft":
		return s.Stage
	case "status":
		return s.Status
	case "publish":
		return s.Publish
	}
	return nil
}
