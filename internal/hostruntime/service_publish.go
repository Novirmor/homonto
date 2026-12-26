package hostruntime

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Stage builds an immutable draft and invalidates the session's earlier one.
func (s *Service) Stage(c Call, args any) (string, error) {
	sess, err := s.guard(c)
	if err != nil {
		return "", err
	}
	inputs, err := s.inputItems(args)
	if err != nil {
		return "", err
	}
	if sess.staging {
		return "", errors.New("draft staging already in progress")
	}
	for _, d := range s.drafts {
		if d.sessionID == c.SessionID() && slices.ContainsFunc(d.items, func(i *Item) bool { return i.Status == "publishing" || i.Status == "uncertain" }) {
			return "", errors.New("publication pending or uncertain; reconcile it before staging another draft")
		}
	}
	now := s.now()
	s.drafts = slices.DeleteFunc(s.drafts, func(d *draft) bool {
		return now >= d.expiresAt && !slices.ContainsFunc(d.items, func(i *Item) bool { return i.Status == "publishing" })
	})
	if len(s.drafts) >= maxDrafts {
		return "", fmt.Errorf("%s draft capacity reached", s.label())
	}
	if sess.current != "" {
		if old := s.draftByID(sess.current); old != nil {
			s.invalidate(old)
		}
	}
	sess.current = ""
	sess.staging = true
	defer func() { sess.staging = false }()
	d := &draft{id: uuid(), sessionID: c.SessionID(), expiresAt: now + ttl.Milliseconds()}
	s.drafts = append(s.drafts, d)
	out, err := s.stageItems(c, sess, d, inputs)
	if err != nil {
		s.invalidate(d)
		s.drafts = slices.DeleteFunc(s.drafts, func(candidate *draft) bool { return candidate == d })
		return "", err
	}
	return out, nil
}

func (s *Service) stageItem(c Call, in InputItem) (*Item, error) {
	c.Progress("Requesting " + s.label() + " read permission")
	if err := s.live(c, nil); err != nil {
		return nil, err
	}
	if err := c.Ask("homonto_"+s.provider.ID()+"_read", []string{in.URL}, map[string]any{"url": in.URL}); err != nil {
		return nil, err
	}
	if err := s.live(c, nil); err != nil {
		return nil, err
	}
	t, err := s.provider.ParseTarget(in.URL)
	if err != nil {
		return nil, err
	}
	snap, err := s.snapshot(transport{s, c}, t)
	if err != nil {
		return nil, err
	}
	if in.BaseOID != snap.BaseOID || in.HeadOID != snap.HeadOID {
		return nil, errors.New("reviewed base/head OIDs differ from remote")
	}
	if in.Kind == KindPRReview && (snap.State != "open" || snap.Merged) {
		return nil, errors.New("formal review requires an open unmerged PR")
	}
	if in.Kind != KindIssueComment {
		in.Body = fmt.Sprintf("%s\n\nReviewed base: %s\nReviewed head: %s", in.Body, in.BaseOID, in.HeadOID)
	}
	if byteLen(in.Body) > 8192 {
		return nil, errors.New("body with reviewed OIDs exceeds 8 KiB")
	}
	t.Repo = snap.Repo.Name
	t.URL = s.provider.CanonicalURL(t, snap.Repo.Name)
	item := &Item{InputItem: in, ItemID: uuid(), Target: t, Snapshot: snap, Status: "pending"}
	item.Payload, err = s.provider.Payload(item)
	if err != nil {
		return nil, err
	}
	return item, nil
}

func (s *Service) stageItems(c Call, sess *session, d *draft, inputs []InputItem) (string, error) {
	for _, in := range inputs {
		item, err := s.stageItem(c, in)
		if err != nil {
			return "", err
		}
		d.items = append(d.items, item)
	}
	total := 0
	seen := map[string]bool{}
	for _, i := range d.items {
		total += byteLen(i.Body)
		key := i.Kind + "\x00" + i.Target.URL + "\x00" + i.Payload
		if seen[key] {
			return "", errors.New("duplicate items in batch")
		}
		seen[key] = true
	}
	if total > 32768 {
		return "", errors.New("batch bodies with OIDs exceed 32 KiB")
	}
	for n, i := range d.items {
		d.question.Questions = append(d.question.Questions, question{
			Header:   fmt.Sprintf("%s %d", s.label(), n+1),
			Question: approvalText(i, n+1, len(d.items)),
			Options: []option{
				{"Decline", "Do not publish this item."},
				{"Revise", "Request a new immutable draft."},
				{"Publish " + uuid(), "Approve this exact destination, actor, payload and reviewed commits."},
			},
		})
	}
	d.batches = s.dialect.batchesOf(len(d.items))
	if err := s.live(c, nil); err != nil {
		return "", err
	}
	if s.now() >= d.expiresAt {
		return "", errors.New("draft expired while staging")
	}
	sess.current = d.id
	c.Progress(s.label() + " preview ready")
	if err := s.live(c, d); err != nil {
		return "", err
	}
	return s.view(d), nil
}

// reconcile adopts a single exact remote match. After an attempted send it
// re-checks liveness both before and after reading the destination.
func (s *Service) reconcile(c Call, x Transport, d *draft, i *Item, checkLive bool) {
	if checkLive && s.live(c, d) != nil {
		return
	}
	matches, err := s.provider.Existing(x, i)
	if err != nil || (checkLive && s.live(c, d) != nil) {
		return
	}
	if len(matches) == 1 {
		i.Receipt = &matches[0]
		i.Status = "published"
		i.Reason = ""
	}
}

// Publish sends only items approved through correlated native question events.
func (s *Service) Publish(c Call, args any) (string, error) {
	d, err := s.get(c, args)
	if err != nil {
		return "", err
	}
	x := transport{s, c}
	for _, i := range d.items {
		if i.Status == "uncertain" {
			s.reconcile(c, x, d, i, false)
		}
	}
	var selected []*Item
	for _, i := range d.items {
		if i.Status == "approved" {
			selected = append(selected, i)
		}
	}
	if len(selected) == 0 {
		return marshal(s.outcomes(d), false), nil
	}
	if err := s.live(c, d); err != nil {
		return "", err
	}
	for _, i := range selected {
		i.Status = "publishing"
	}
	for _, i := range selected {
		attempted, step, err := s.publishOne(c, x, d, i)
		if err == nil {
			continue
		}
		if attempted {
			i.Status, i.Reason = "uncertain", "publication outcome uncertain; never resend this item"
			s.reconcile(c, x, d, i, true)
		} else {
			// Report only a classified reason or a fixed step, never raw
			// subprocess output.
			i.Status, i.Reason = "blocked", "Publication stopped while "+step+"; nothing sent. Resolve the blocker before creating a new draft."
			if step == "requesting host permission" && PermissionDenied(err) {
				i.Reason = "Host permission denied; nothing sent."
			}
		}
	}
	return marshal(s.outcomes(d), false), nil
}

func shellQuote(argv []string) string {
	parts := make([]string, len(argv))
	for n, a := range argv {
		plain := a != ""
		for _, c := range a {
			if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.ContainsRune("_./:-", c)) {
				plain = false
				break
			}
		}
		if plain {
			parts[n] = a
		} else {
			parts[n] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
	}
	return strings.Join(parts, " ")
}

// publishOne sends one approved item after a fresh permission, duplicate and
// destination check. step names where it stopped, for a blocked item.
func (s *Service) publishOne(c Call, x Transport, d *draft, i *Item) (attempted bool, step string, err error) {
	step = "validating the draft"
	if err := s.live(c, d); err != nil {
		return false, step, err
	}
	pattern := shellQuote(s.provider.PublishCommand(i))
	c.Progress("Requesting " + s.label() + " publication permission")
	if err := s.live(c, d); err != nil {
		return false, step, err
	}
	step = "requesting host permission"
	if err := c.Ask("bash", []string{pattern}, map[string]any{"draftID": d.id, "itemID": i.ItemID, "url": i.Target.URL, "payload": i.Payload}); err != nil {
		return false, step, err
	}
	step = "checking existing " + s.label() + " publications"
	if err := s.live(c, d); err != nil {
		return false, step, err
	}
	matches, err := s.provider.Existing(x, i)
	if err != nil {
		return false, step, err
	}
	step = "rechecking the " + s.label() + " destination"
	if err := s.live(c, d); err != nil {
		return false, step, err
	}
	fresh, err := s.snapshot(x, i.Target)
	if err != nil {
		return false, step, err
	}
	if err := s.live(c, d); err != nil {
		return false, step, err
	}
	switch {
	case !fresh.equal(i.Snapshot):
		i.Status, i.Reason = "stale", "destination snapshot or authenticated actor changed"
		return false, step, nil
	case len(matches) > 1:
		i.Status, i.Reason = "uncertain", "multiple matching remote publications"
		return false, step, nil
	case len(matches) == 1:
		i.Receipt, i.Status = &matches[0], "published"
		return false, step, nil
	}
	step = "validating the draft before sending"
	if err := s.provider.Preflight(x, i); err != nil {
		return false, step, err
	}
	c.Progress("Ready to publish " + s.label() + " draft")
	if err := s.live(c, d); err != nil {
		return false, step, err
	}
	r, err := s.provider.Publish(x, i)
	if err != nil {
		return true, step, err
	}
	i.Receipt, i.Status = &r, "published"
	return true, step, nil
}

// --- harness events -------------------------------------------------------

// exactJSON compares two values as JSON documents: structs and decoded maps
// compare alike because both re-encode with sorted object keys.
func exactJSON(a, b any) bool {
	canonical := func(v any) string {
		out, err := decode(marshal(v, false))
		if err != nil {
			return "\x00invalid"
		}
		return marshal(out, false)
	}
	return canonical(a) == canonical(b)
}

func (s *Service) currentDraft(sessionID string) (*session, *draft) {
	sess := s.sessions[sessionID]
	if sess == nil || sess.current == "" {
		return sess, nil
	}
	return sess, s.draftByID(sess.current)
}

func allPending(items []*Item) bool {
	for _, i := range items {
		if i.Status != "pending" {
			return false
		}
	}
	return true
}
