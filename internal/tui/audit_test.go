package tui

import (
	"github.com/AndreyJVM/container-ctl/internal/module"
	tea "github.com/charmbracelet/bubbletea"
	"testing"
	"time"
)

func TestAuditSwarm(t *testing.T) {
	m := NewModel(2*time.Second, 1, "audit")
	if !m.buildFetchOptions(m.Registry(), m.moduleContext()).IncludeSwarm {
		t.Error("default poll omits Swarm discovery")
	}
}
func TestAuditLateLogs(t *testing.T) {
	m := NewModel(2*time.Second, 1, "audit")
	m.activeModal = ModalLogs
	m.logsTargetID = "B"
	m.logsLines = []string{"current"}
	updated, _ := m.Update(logsFetchedMsg{targetID: "A", lines: []string{"old"}, refresh: true})
	if updated.(Model).logsTargetID != "B" {
		t.Error("reply A replaced B")
	}
}
func TestAuditLateSnapshot(t *testing.T) {
	m := NewModel(2*time.Second, 1, "audit")
	m.applyActionsData(dataFetchedMsg{Sequence: 2, Timestamp: "12:00:02"})
	m.applyActionsData(dataFetchedMsg{Sequence: 1, Timestamp: "12:00:01"})
	if m.lastUpdate != "12:00:02" {
		t.Error("older snapshot accepted")
	}
}

func TestPollCoalescesTicks(t *testing.T) {
	m := NewModel(time.Second, 1, "test")
	if m.requestRefresh() == nil {
		t.Fatal("first refresh missing")
	}
	for range 100 {
		if m.requestRefresh() != nil {
			t.Fatal("parallel poll")
		}
	}
	result, next := m.Update(dataFetchedMsg{Sequence: 1})
	if next == nil {
		t.Fatal("lost queued refresh")
	}
	if _, again := result.(Model).Update(dataFetchedMsg{Sequence: 2}); again != nil {
		t.Fatal("more than one queued poll")
	}
}

func TestClosedModalRejectsLateResponse(t *testing.T) {
	m := NewModel(time.Second, 1, "test")
	m, old := m.requestModal(func() tea.Msg { return inspectFetchedMsg{targetID: "same"} })
	m.closeModal()
	m, current := m.requestModal(func() tea.Msg { return inspectFetchedMsg{targetID: "same"} })
	after, _ := m.Update(old())
	if after.(Model).activeModal != ModalNone {
		t.Fatal("late response reopened inspect")
	}
	after, _ = after.(Model).Update(current())
	if after.(Model).activeModal != ModalInspect {
		t.Fatal("current response ignored")
	}
}

func TestSwarmDiscoveryRespectsDisable(t *testing.T) {
	m := NewModel(time.Second, 1, "test")
	d := dataFetchedMsg{}
	d.Swarm.IsActive = true
	m.applyActionsData(d)
	if !m.IsSwarmVisible() {
		t.Fatal("active Swarm hidden")
	}
	m.applyActionsData(dataFetchedMsg{})
	if m.IsSwarmVisible() {
		t.Fatal("inactive Swarm visible")
	}
	disabled := false
	m.Registry().SetModuleConfig(module.IDSwarm, module.Config{Enabled: &disabled})
	if m.buildFetchOptions(m.Registry(), m.moduleContext()).IncludeSwarm {
		t.Fatal("disabled swarm polled")
	}
}

func BenchmarkDashboard(b *testing.B) {
	m := NewModel(time.Second, 1, "test")
	m.width, m.height = 120, 40
	b.ReportAllocs()
	for b.Loop() {
		_ = m.View()
	}
}
