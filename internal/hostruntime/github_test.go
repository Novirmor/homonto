package hostruntime

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

type githubAPI func([]string, *string) (string, error)

func (api githubAPI) Run(argv []string, stdin *string) (string, error) {
	return api(argv, stdin)
}

func TestGitHubReviewBindsActorDestinationAndCommit(t *testing.T) {
	g := GitHub{}
	const url = "https://github.com/team/app/pull/7"
	const base = "2222222222222222222222222222222222222222"
	host, name, err := g.Origin("git@github.com:team/app.git")
	if err != nil || host != "github.com" || name != "team/app" {
		t.Fatalf("origin: %s %s %v", host, name, err)
	}
	target, err := g.ParseTarget(url)
	if err != nil || !target.Change || target.Number != 7 || g.CanonicalURL(target, name) != url {
		t.Fatalf("target: %+v %v", target, err)
	}
	responses := map[string]string{
		"user":                   `{"id":42,"login":"me"}`,
		"repos/team/app":         `{"id":1,"full_name":"team/app","html_url":"https://github.com/team/app"}`,
		"repos/team/app/pulls/7": fmt.Sprintf(`{"id":99,"number":7,"state":"open","title":"Review","updated_at":"2026-01-02T03:04:05Z","locked":false,"body":null,"html_url":%q,"base":{"repo":{"id":1},"sha":%q},"head":{"sha":%q},"merged":false,"draft":false}`, url, base, fakeOID),
	}
	read := githubAPI(func(args []string, stdin *string) (string, error) {
		if stdin != nil || !slices.Contains(args, "GET") || !slices.Contains(args, host) {
			t.Fatalf("unexpected read: %v", args)
		}
		return responses[args[len(args)-1]], nil
	})
	repo, err := g.Repository(read, host, name)
	if err != nil {
		t.Fatal(err)
	}
	actor, err := g.Actor(read, host)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := g.Destination(read, target, repo)
	if err != nil || snap.HeadOID != fakeOID || snap.BaseOID != base || snap.Body != nil {
		t.Fatalf("pull snapshot: %+v %v", snap, err)
	}
	snap.Actor, snap.Repo = actor, repo
	item := &Item{Target: target, Snapshot: snap, InputItem: InputItem{
		Kind: KindPRReview, URL: url, BaseOID: base, HeadOID: fakeOID, ReviewEvent: EventRequestChanges, Body: "Fix \"x\".\nZażółć.",
	}}
	if err := g.ValidateItem(item.InputItem, target); err != nil {
		t.Fatal(err)
	}
	item.Payload, err = g.Payload(item)
	if err != nil {
		t.Fatal(err)
	}
	receipt := map[string]any{
		"id": 31, "user": map[string]any{"id": 42, "login": "me"}, "body": item.Body,
		"html_url": url + "#pullrequestreview-31", "commit_id": fakeOID, "state": "CHANGES_REQUESTED",
		"pull_request_url": "https://api.github.com/repos/team/app/pulls/7",
	}
	calls := 0
	post := githubAPI(func(args []string, stdin *string) (string, error) {
		calls++
		if !slices.Equal(args, g.PublishCommand(item)) || !slices.Contains(args, "POST") ||
			!slices.Contains(args, "repos/team/app/pulls/7/reviews") || stdin == nil {
			t.Fatalf("unexpected publication: %v", args)
		}
		var payload map[string]string
		if err := json.Unmarshal([]byte(*stdin), &payload); err != nil || len(payload) != 3 ||
			payload["body"] != item.Body || payload["commit_id"] != fakeOID || payload["event"] != "REQUEST_CHANGES" {
			t.Fatalf("wrong review payload: %v %v", payload, err)
		}
		data, err := json.Marshal(receipt)
		return string(data), err
	})
	if err := g.Preflight(post, item); err != nil || calls != 0 {
		t.Fatalf("preflight sent a request or failed: %v", err)
	}
	got, err := g.Publish(post, item)
	if err != nil || calls != 1 || got.ID != NumberID(31) || got.URL != receipt["html_url"] {
		t.Fatalf("receipt %+v, calls %d, err %v", got, calls, err)
	}
	for field, wrong := range map[string]any{
		"user": map[string]any{"id": 43, "login": "me"}, "body": "different", "commit_id": base,
		"state": "COMMENTED", "html_url": url + "#pullrequestreview-32",
		"pull_request_url": "https://api.github.com/repos/team/app/pulls/8",
	} {
		previous := receipt[field]
		receipt[field] = wrong
		if _, err := g.Publish(post, item); err == nil {
			t.Errorf("accepted mismatched receipt %s", field)
		}
		receipt[field] = previous
	}
}

func TestGitHubIssueCommentCannotSwitchToPullRequest(t *testing.T) {
	g := GitHub{}
	i := githubIssueItem()
	url := "https://github.com/team/app/issues/7"
	target, err := g.ParseTarget(url)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.ValidateItem(i.InputItem, target); err != nil {
		t.Fatal(err)
	}
	reply := &pagesTransport{pages: `{"id":99,"number":7,"state":"open","title":"Issue","updated_at":"2026-01-02T03:04:05Z","locked":false,"body":"description","html_url":"https://github.com/team/app/issues/7"}`}
	snap, err := g.Destination(reply, target, i.Snapshot.Repo)
	if err != nil || snap.Body == nil || *snap.Body != "description" {
		t.Fatalf("issue: %+v %v", snap, err)
	}
	reply.pages = strings.TrimSuffix(reply.pages, "}") + `,"pull_request":{}}`
	if _, err := g.Destination(reply, target, i.Snapshot.Repo); err == nil {
		t.Fatal("accepted a pull request as an issue")
	}
	i.Payload, err = g.Payload(i)
	if err != nil || i.Payload != `{"body":"Findings."}` {
		t.Fatalf("comment payload: %s %v", i.Payload, err)
	}
	reply.pages = githubComment(10, "me", 42, i.Body)
	got, err := g.Publish(reply, i)
	if err != nil || got.URL != url+"#issuecomment-10" {
		t.Fatalf("issue receipt: %+v %v", got, err)
	}
}

func TestGitHubRejectsAmbiguousTargetsAndUnreviewedChanges(t *testing.T) {
	g := GitHub{}
	const root = "https://github.com/team/app/"
	for _, path := range []string{"issues/0", "pull/01", "pull/7?x=1", "issues/9007199254740992", "pull/7/files"} {
		if _, err := g.ParseTarget(root + path); err == nil {
			t.Errorf("accepted %q", path)
		}
	}
	target, err := g.ParseTarget(root + "pull/7")
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range []InputItem{
		{Kind: KindIssueComment},
		{Kind: KindPRComment, HeadOID: fakeOID},
		{Kind: KindPRReview, BaseOID: fakeOID, HeadOID: fakeOID, ReviewEvent: "APPROVE"},
	} {
		if err := g.ValidateItem(in, target); err == nil {
			t.Errorf("accepted invalid item %+v", in)
		}
	}
}

// pagesTransport answers the paginated comment listing with one compact JSON
// page per line, as `gh api --paginate --jq .` prints on every gh version.
type pagesTransport struct {
	argv  [][]string
	pages string
}

func (p *pagesTransport) Run(argv []string, _ *string) (string, error) {
	p.argv = append(p.argv, argv)
	return p.pages, nil
}

func githubIssueItem() *Item {
	return &Item{
		InputItem: InputItem{Kind: KindIssueComment, Body: "Findings."},
		Target:    Target{Host: "github.com", Repo: "team/app", Number: 7, Type: "issues"},
		Snapshot:  Snapshot{Repo: Repo{Host: "github.com", ID: NumberID(1), Name: "team/app"}, Actor: Actor{ID: NumberID(42), Login: "me"}},
	}
}

func githubComment(id int, login string, userID int, body string) string {
	return fmt.Sprintf(`{"id":%d,"user":{"id":%d,"login":%q},"body":%q,"html_url":"https://github.com/team/app/issues/7#issuecomment-%d","issue_url":"https://api.github.com/repos/team/app/issues/7"}`,
		id, userID, login, body, id)
}

func TestGitHubExistingReadsEveryPageWithoutSlurp(t *testing.T) {
	i := githubIssueItem()
	x := &pagesTransport{pages: "[" + githubComment(1, "other", 9, "Findings.") + "]\n[" + githubComment(2, "me", 42, "Findings.") + "," + githubComment(3, "me", 42, "else") + "]\n"}
	got, err := GitHub{}.Existing(x, i)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != NumberID(2) {
		t.Fatalf("matches = %+v, want the one on the second page", got)
	}
	argv := x.argv[0]
	if !slices.Contains(argv, "--paginate") || !slices.Contains(argv, "--jq") || slices.Contains(argv, "--slurp") {
		t.Fatalf("argv %v must page with --jq, not --slurp", argv)
	}
	for _, bad := range []string{"{}\n", "[1]\nnot json\n", strings.Repeat("[]\n", 1001)} {
		if _, err := (GitHub{}).Existing(&pagesTransport{pages: bad}, i); err == nil {
			t.Errorf("malformed pages %.20q accepted", bad)
		}
	}
}
