package app

import (
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/agent"
)

// A conversation keeps one session ID across its questions, so services
// routing by it (OpenCode) reuse its prompt cache; a new one gets another.
func TestQASessionIDFollowsConversation(t *testing.T) {
	model := &scripted{steps: []func(agent.Request) agent.Message{reply("一"), reply("二"), reply("三")}}
	a, _ := qaApp(t, model)
	var ids []string
	inner := a.qa.provider
	a.qa.provider = func(s agent.Settings) agent.Provider {
		ids = append(ids, s.Session)
		return inner(s)
	}
	sp := a.state.ActiveSpace().ID
	a.ask(sp, "第一个问题")
	a.ask(sp, "追问")
	a.clearQA()
	a.ask(sp, "新对话")
	if len(ids) != 3 || !strings.HasPrefix(ids[0], "ses_") || ids[1] != ids[0] || ids[2] == ids[0] || !strings.HasPrefix(ids[2], "ses_") {
		t.Fatalf("session IDs %q", ids)
	}
}
