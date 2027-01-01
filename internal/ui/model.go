// SPDX-License-Identifier: AGPL-3.0-only
package ui

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"github.com/KoinaAI/CentOS-Init/internal/engine"
)

type screen int

const (
	choose screen = iota
	edit
	review
	running
	result
)

type model struct {
	version, host      string
	width, height      int
	stage              screen
	dry                bool
	tasks              []engine.Task
	cursor             int
	form               *huh.Form
	draft              string
	notice             string
	plan               []engine.Task
	current            int
	confirm            bool
	session            *engine.Session
	started            time.Time
	elapsed            time.Duration
	skipped            map[int]bool
	frame              int
	logs               []string
	expanded, stopping bool
	failure            error
}

func newModel(version string, dry bool) *model {
	host, _ := os.Hostname()
	return &model{version: version, host: host, dry: dry, tasks: engine.Tasks(runtime.GOARCH), width: 80, height: 24}
}

func Run(version string, dry bool) error {
	m := newModel(version, dry)
	_, err := tea.NewProgram(m).Run()
	if err != nil {
		return err
	}
	if m.session != nil {
		fmt.Println("日志与备份", m.session.Dir)
	}
	return m.failure
}

func (m *model) Init() tea.Cmd { return nil }

func (m *model) openEditor() tea.Cmd {
	task := m.tasks[m.cursor]
	m.draft = task.Value
	var field huh.Field
	if task.ID == "hostname" {
		field = huh.NewInput().Title("主机名").CharLimit(63).Value(&m.draft).Validate(engine.ValidateHostname)
	} else {
		field = huh.NewSelect[string]().Title(task.Name).Options(huh.NewOptions(task.Options...)...).Value(&m.draft).Height(6)
	}
	keys := huh.NewDefaultKeyMap()
	keys.Select.Filter.SetEnabled(false)
	m.form = huh.NewForm(huh.NewGroup(field)).
		WithTheme(huh.ThemeFunc(editorTheme)).WithKeyMap(keys).
		WithShowHelp(false).WithWidth(m.innerWidth() - 4)
	m.stage = edit
	return m.form.Init()
}

func (m *model) updateEditor(msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyPressMsg); ok && key.Code == tea.KeyEsc {
		m.stage = choose
		m.form = nil
		return nil
	}
	_, cmd := m.form.Update(msg)
	if m.form.State == huh.StateCompleted {
		task := &m.tasks[m.cursor]
		task.Value = m.draft
		task.Selected = true
		m.notice = "已选中 " + task.Name + " · " + task.Value
		m.stage = choose
		m.form = nil
		return nil
	}
	return cmd
}

func (m *model) buildPlan() {
	m.plan = nil
	for i, t := range m.tasks {
		if !t.Selected {
			continue
		}
		if err := t.Validate(); err != nil {
			m.cursor = i
			m.notice = err.Error()
			return
		}
		m.plan = append(m.plan, t)
	}
	if len(m.plan) == 0 {
		m.notice = "按空格选择至少一项任务"
		return
	}
	m.stage = review
	m.confirm = false
	m.current = 0
}

func (m *model) selectTask(key tea.KeyPressMsg) tea.Cmd {
	m.notice = ""
	t := &m.tasks[m.cursor]
	switch key.Code {
	case tea.KeyUp:
		m.cursor = (m.cursor + len(m.tasks) - 1) % len(m.tasks)
	case tea.KeyDown:
		m.cursor = (m.cursor + 1) % len(m.tasks)
	case tea.KeyHome:
		m.cursor = 0
	case tea.KeyEnd:
		m.cursor = len(m.tasks) - 1
	case tea.KeySpace, tea.KeyRight:
		if t.Unavailable != "" {
			m.notice = t.Unavailable
			break
		}
		if key.Code == tea.KeyRight {
			if t.Editable() {
				return m.openEditor()
			}
			m.notice = "此任务可直接用空格勾选"
		} else {
			t.Selected = !t.Selected
		}
	case tea.KeyTab:
		for n := 1; n < len(m.tasks); n++ {
			i := (m.cursor + n) % len(m.tasks)
			if m.tasks[i].Group != t.Group {
				m.cursor = i
				break
			}
		}
	case tea.KeyEnter:
		m.buildPlan()
	case tea.KeyEsc:
		return tea.Quit
	}
	return nil
}

type tickMsg struct{}
type taskDone struct{ err error }

func tick() tea.Cmd {
	return tea.Tick(130*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m *model) runNext() tea.Cmd {
	task := m.plan[m.current]
	session := m.session
	return func() tea.Msg {
		if session == nil {
			return taskDone{task.Validate()}
		}
		return taskDone{session.Run(task)}
	}
}

func (m *model) start() tea.Cmd {
	m.current = 0
	m.started = time.Now()
	m.elapsed = 0
	m.skipped = make(map[int]bool)
	m.stage = running
	m.failure = nil
	m.logs = nil
	m.stopping = false
	m.expanded = false
	if !m.dry {
		m.session, m.failure = engine.Start()
		if m.failure != nil {
			m.stage = result
			return nil
		}
	}
	return tea.Batch(tick(), m.runNext())
}

func (m *model) finishTask(msg taskDone) tea.Cmd {
	if msg.err == engine.ErrSkipped {
		m.skipped[m.current] = true
		msg.err = nil
	}
	m.failure = msg.err
	if m.session != nil {
		m.logs = m.session.Tail()
	}
	if msg.err == nil {
		m.current++
	}
	if m.current < len(m.plan) && m.failure == nil && !m.stopping {
		return m.runNext()
	}
	if m.session != nil {
		m.session.Close()
	}
	if m.stopping && m.current < len(m.plan) && m.failure == nil {
		m.failure = fmt.Errorf("已在当前任务结束后停止")
	}
	m.elapsed = time.Since(m.started)
	m.stage = result
	return nil
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
		if m.form != nil {
			m.form.WithWidth(m.innerWidth() - 4)
		}
		return m, nil
	case tickMsg:
		if m.stage != running {
			return m, nil
		}
		m.frame++
		if m.session != nil {
			m.logs = m.session.Tail()
		}
		return m, tick()
	case taskDone:
		return m, m.finishTask(v)
	}
	key, isKey := msg.(tea.KeyPressMsg)
	if isKey && key.String() == "ctrl+c" {
		if m.stage == running {
			m.stopping = true
			return m, nil
		}
		return m, tea.Quit
	}
	if m.width < 40 || m.height < 15 {
		if isKey && key.Code == tea.KeyEsc && m.stage != running {
			return m, tea.Quit
		}
		return m, nil
	}
	if m.stage == edit {
		return m, m.updateEditor(msg)
	}
	if !isKey {
		return m, nil
	}
	switch m.stage {
	case choose:
		return m, m.selectTask(key)
	case review:
		switch key.Code {
		case tea.KeyEsc:
			m.stage = choose
		case tea.KeyLeft, tea.KeyRight, tea.KeyTab:
			m.confirm = !m.confirm
		case tea.KeyDown:
			m.current = min(m.current+1, len(m.plan)-1)
		case tea.KeyUp:
			m.current = max(0, m.current-1)
		case tea.KeyEnter:
			if !m.confirm {
				m.stage = choose
				return m, nil
			}
			return m, m.start()
		}
	case running:
		if key.Code == tea.KeyTab {
			m.expanded = !m.expanded
		}
		if key.Code == tea.KeyEsc {
			m.stopping = !m.stopping
		}
	case result:
		switch key.Code {
		case tea.KeyEnter:
			return m, tea.Quit
		case tea.KeyTab:
			m.expanded = !m.expanded
		case tea.KeyEsc:
			if m.dry {
				m.stage = choose
				m.notice = "预演结束，可以继续调整任务"
				return m, nil
			}
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m *model) selectedCount() int {
	count := 0
	for _, task := range m.tasks {
		if task.Selected {
			count++
		}
	}
	return count
}

func (m *model) machine() string {
	arch := runtime.GOARCH
	if arch == "amd64" {
		arch = "x86_64"
	}
	return strings.Join([]string{"Stream 10", arch, fmt.Sprintf("%d CPU", runtime.NumCPU())}, "  ·  ")
}
