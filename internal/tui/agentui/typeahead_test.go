package agentui

import (
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/matteo-psnt/termwise/internal/agent"
)

func typed(s string) []tea.Msg {
	var out []tea.Msg
	for _, r := range s {
		out = append(out, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return out
}

// approvalUnder opens an approval prompt on m and returns where the decision
// arrives.
func approvalUnder(m Model) (Model, chan agent.Decision) {
	reply := make(chan agent.Decision, 1)
	return applyAll(m, agent.NeedsApproval{Command: "rm -rf build", Reply: reply}), reply
}

func TestTypingWhenAnApprovalOpensDoesNotAnswerIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newEventTestModel(t)
		m.input.Focus()
		m = update(t, m, typed("tr")...)
		m, reply := approvalUnder(m)
		for _, k := range append(typed("y 1?"), keyEnter) {
			time.Sleep(typingPause / 2)
			m = update(t, m, k)
		}
		if len(reply) != 0 || m.state != stateApproval || m.showHelp {
			t.Fatalf("typing answered the prompt: replies=%d state=%v help=%v", len(reply), m.state, m.showHelp)
		}
		if got := m.input.Value(); got != "try 1?" {
			t.Errorf("message = %q, want nothing lost", got)
		}

		time.Sleep(typingPause)
		m = update(t, m, typed("y")...)
		if len(reply) != 1 || !(<-reply).Approved {
			t.Error("y after a pause should approve")
		}
		if got := m.input.Value(); got != "try 1?" {
			t.Errorf("the answer went into the message: %q", got)
		}
	})
}

func TestPromptIgnoresKeysUntilItCanBeRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, reply := approvalUnder(newEventTestModel(t))
		m = update(t, m, typed("y")...)
		if len(reply) != 0 || m.input.Value() != "" {
			t.Fatalf("replies=%d message=%q", len(reply), m.input.Value())
		}
		time.Sleep(promptSettle)
		update(t, m, typed("y")...)
		if len(reply) != 1 {
			t.Error("y should approve once the prompt has settled")
		}
	})
}

func TestEscSkipsAPromptAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newEventTestModel(t)
		m.input.Focus()
		m, reply := approvalUnder(update(t, m, typed("x")...))
		update(t, m, keyEsc)
		if len(reply) != 1 || (<-reply).Approved {
			t.Error("esc should skip the command")
		}
	})
}

func TestTypingDoesNotAcceptAProposalOrAnswerAQuestion(t *testing.T) {
	for name, ev := range map[string]agent.Event{
		"proposal": agent.Done{Proposal: "make clean"},
		"question": agent.Ask{Question: "Which?", Options: []string{"one", "two"}, Reply: make(chan string, 1)},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m := newEventTestModel(t)
				m.input.Focus()
				m = applyAll(update(t, m, typed("x")...), ev)
				opened := m.state
				m = update(t, m, append(typed("a1"), keyEnter)...)
				if m.quitting || m.state != opened || m.input.Value() != "xa1" {
					t.Errorf("quitting=%v state=%v (was %v) message=%q", m.quitting, m.state, opened, m.input.Value())
				}
			})
		})
	}
}

func TestEditingAProposalKeepsTheMessage(t *testing.T) {
	m := newEventTestModel(t)
	m.input.Focus()
	m = applyAll(update(t, m, typed("next, ")...), agent.Done{Proposal: "make"})
	m = update(t, settled(m), typed("e")...)
	if got := m.input.Value(); got != "make" {
		t.Fatalf("editing %q", got)
	}
	m = update(t, m, keyEsc)
	if got := m.input.Value(); got != "next, " {
		t.Errorf("message after cancelling the edit = %q", got)
	}
}
