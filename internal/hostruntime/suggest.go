package hostruntime

// Suggester counts explicit approvals of exact shell commands, as OpenCode's
// permission-observer does (ADR 0029): two approved runs of one command by
// one agent, never refused, yield one suggestion. Claude Code reports the
// permission prompt and, separately, that the tool ran, so a prompt followed
// by the same call's PostToolUse is an approval; a refusal or a prompt left
// unanswered when the worker stopped disqualifies the command. Nothing is
// written: the user reviews the rendered snippet.
type Suggester struct {
	pending    map[string]string // agent\x00request digest -> command
	candidates map[string]*candidate
	suggested  map[string]bool
}

type candidate struct {
	allows int
	denied bool
}

// suggestCapacity bounds every table.
const suggestCapacity = 4096

func (g *Suggester) init() {
	if g.pending == nil {
		g.pending, g.candidates, g.suggested = map[string]string{}, map[string]*candidate{}, map[string]bool{}
	}
}

// Asked records a prompt for a shell command.
func (g *Suggester) Asked(agent, digest, command string) {
	g.init()
	if command != "" && len(g.pending) < suggestCapacity {
		g.pending[agent+"\x00"+digest] = command
	}
}

// Ran settles a prompt as approved and returns the command when it has now
// been approved twice.
func (g *Suggester) Ran(agent, digest string) string {
	g.init()
	command, ok := g.pending[agent+"\x00"+digest]
	if !ok {
		return ""
	}
	delete(g.pending, agent+"\x00"+digest)
	id := agent + "\x00" + command
	c := g.candidates[id]
	if c == nil {
		if len(g.candidates) >= suggestCapacity {
			return ""
		}
		c = &candidate{}
		g.candidates[id] = c
	}
	if c.denied || g.suggested[id] {
		return ""
	}
	c.allows++
	if c.allows < 2 {
		return ""
	}
	delete(g.candidates, id)
	g.suggested[id] = true
	return command
}

// Refused settles a prompt as refused; the command is never suggested.
func (g *Suggester) Refused(agent, digest string) {
	g.init()
	command, ok := g.pending[agent+"\x00"+digest]
	if !ok {
		return
	}
	delete(g.pending, agent+"\x00"+digest)
	g.deny(agent, command)
}

// Stopped refuses every prompt a worker left unsettled.
func (g *Suggester) Stopped(agent string) {
	g.init()
	for key, command := range g.pending {
		if len(key) > len(agent) && key[:len(agent)+1] == agent+"\x00" {
			delete(g.pending, key)
			g.deny(agent, command)
		}
	}
}

func (g *Suggester) deny(agent, command string) {
	id := agent + "\x00" + command
	if c := g.candidates[id]; c != nil {
		c.denied = true
	} else if len(g.candidates) < suggestCapacity {
		g.candidates[id] = &candidate{denied: true}
	}
}
