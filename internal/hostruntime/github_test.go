package hostruntime

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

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
