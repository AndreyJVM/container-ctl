package tui

import (
	"github.com/AndreyJVM/container-ctl/internal/tui/actions"
	tea "github.com/charmbracelet/bubbletea"
	"sync"
)

// Model copies share one polling slot. Release it only when Update has
// consumed the result, so a slow cycle cannot overtake its successor.
type pollGate struct {
	mu           sync.Mutex
	sequence     uint64
	busy, queued bool
}

func (g *pollGate) begin() uint64 {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.busy {
		g.queued = true
		return 0
	}
	g.busy = true
	g.sequence++
	return g.sequence
}

func (g *pollGate) finish(id uint64) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.busy || id != g.sequence {
		return false
	}
	again := g.queued
	g.busy, g.queued = false, false
	return again
}

func (m Model) requestRefresh() tea.Cmd {
	if m.poll == nil {
		return m.FetchDataCmd()
	}
	id := m.poll.begin()
	if id == 0 {
		return nil
	}
	opts := m.buildFetchOptions(m.Registry(), m.moduleContext())
	return func() tea.Msg {
		d := actions.FetchAllDataWithOptions(opts)
		d.Sequence = id
		return d
	}
}

func (m Model) requestModal(cmd tea.Cmd) (Model, tea.Cmd) {
	m.modalGeneration++
	id := m.modalGeneration
	return m, func() tea.Msg {
		switch msg := cmd().(type) {
		case logsFetchedMsg:
			msg.generation = id
			return msg
		case inspectFetchedMsg:
			msg.generation = id
			return msg
		default:
			return msg
		}
	}
}
