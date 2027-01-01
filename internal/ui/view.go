// SPDX-License-Identifier: AGPL-3.0-only
package ui

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	lip "charm.land/lipgloss/v2"
	"github.com/KoinaAI/CentOS-Init/internal/engine"
	"github.com/charmbracelet/x/ansi"
)

var (
	aqua    = lip.Color("#59DED0")
	ink     = lip.Color("#10272B")
	strong  = lip.NewStyle().Bold(true)
	muted   = lip.NewStyle().Foreground(lip.Color("#94A3B8"))
	accent  = strong.Foreground(aqua)
	active  = strong.Background(aqua).Foreground(ink)
	cursor  = strong.Background(lip.Color("#163B42")).Foreground(lip.Color("#A6F6EC"))
	warning = lip.NewStyle().Foreground(lip.Color("#FFC071"))
	divider = lip.NewStyle().Foreground(lip.Color("#496075"))
)

func editorTheme(dark bool) *huh.Styles {
	theme := huh.ThemeBase(dark)
	field := &theme.Focused
	field.Base = field.Base.BorderForeground(aqua)
	field.Title = strong
	field.SelectSelector = accent.SetString("▸ ")
	field.SelectedOption = accent
	field.TextInput.Prompt = accent
	field.TextInput.Cursor = active
	field.ErrorMessage = warning
	return theme
}

func safe(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, ansi.Strip(s))
}

func (m *model) innerWidth() int { return max(36, min(m.width-4, 96)) }
func pair(width int, left, right string) string {
	available := width - lip.Width(right) - 1
	if available < 1 {
		return ansi.Truncate(left, width, "…")
	}
	left = ansi.Truncate(left, available, "…")
	return left + strings.Repeat(" ", width-lip.Width(left)-lip.Width(right)) + right
}

func (m *model) View() tea.View {
	v := tea.NewView("")
	v.AltScreen = true
	if m.width < 40 || m.height < 15 {
		v.Content = "请将终端调至 40 × 15 以上"
		return v
	}
	w := m.innerWidth()
	h := min(m.height, 32)
	rule := divider.Render(strings.Repeat("─", w))
	mode := muted.Render(m.version)
	if m.dry {
		mode = warning.Render("预演") + "  " + mode
	}
	name := active.Render(" CentOS Init ")
	if w >= 62 {
		name += "  " + muted.Render(m.machine())
	}
	rows := []string{pair(w, name, mode), rule}
	var body []string
	var help string
	switch m.stage {
	case choose:
		body, help = m.selection(w, h-4)
	case edit:
		task := m.tasks[m.cursor]
		body = []string{pair(w, accent.Render("编辑参数"), muted.Render("当前  "+safe(task.Value))), ""}
		body = append(body, strings.Split(m.form.View(), "\n")...)
		if h >= 20 {
			body = append(body, "")
			body = append(body, strings.Split(ansi.Wrap(task.Detail, w, ""), "\n")...)
		}
		help = "↑↓ 选择   Enter 保存并勾选   Esc 取消"
		if m.tasks[m.cursor].ID == "hostname" {
			help = "Enter 保存并勾选   Esc 取消"
		}
	case review:
		body, help = m.review(w, h-4)
	case running, result:
		body, help = m.progress(w, h-4)
	}
	rows = append(rows, body[:min(len(body), h-4)]...)
	for len(rows) < h-2 {
		rows = append(rows, "")
	}
	rows = append(rows, rule, muted.Render(help))
	margin := strings.Repeat(" ", (m.width-w)/2)
	for i, row := range rows {
		rows[i] = margin + ansi.Truncate(row, w, "…")
	}
	v.Content = strings.Repeat("\n", (m.height-h)/2) + strings.Join(rows, "\n")
	return v
}

func visible(total, focus, limit int) (int, int) {
	count := min(total, max(limit, 1))
	start := max(0, min(total-count, focus-count/2))
	return start, start + count
}

func (m *model) selection(w, h int) ([]string, string) {
	current := m.tasks[m.cursor]
	heading := strong.Render("选择初始化任务")
	if w >= 68 {
		heading += "  " + muted.Render(ansi.Truncate(safe(m.host), 24, "…"))
	}
	rows := []string{pair(w, heading, accent.Render(fmt.Sprintf("已选 %d / %d", m.selectedCount(), len(m.tasks))))}
	detail := current.Detail
	if current.Unavailable != "" {
		detail = current.Unavailable
	}
	description := strings.Split(ansi.Wrap(detail, w-2, ""), "\n")
	room := h - 5
	if h >= len(m.tasks)+7 {
		rows = append(rows, "")
		room--
	}
	start, end := visible(len(m.tasks), m.cursor, room)
	for i := start; i < end; i++ {
		t := m.tasks[i]
		group := "    "
		if i == start || t.Group != m.tasks[i-1].Group {
			group = t.Group
		}
		marker := "○"
		if t.Selected {
			marker = "✓"
		}
		value := safe(t.Value)
		if t.Editable() {
			value += "  ›"
		}
		if t.Unavailable != "" {
			marker = "–"
			value = "架构限制"
		}
		left := group + "   " + marker + "  " + t.Name
		right := ansi.Truncate(value, max(9, w-27), "…") + " "
		if i == m.cursor {
			rows = append(rows, cursor.Render(pair(w, "▸ "+left, right)))
			continue
		}
		mark := muted.Render(marker)
		if t.Selected {
			mark = accent.Render(marker)
		}
		left = "  " + muted.Render(group) + "   " + mark + "  " + t.Name
		rows = append(rows, pair(w, left, muted.Render(right)))
	}
	for len(rows) < h-4 {
		rows = append(rows, "")
	}
	caption := accent.Render(current.Name)
	if m.notice != "" {
		caption = warning.Render(m.notice)
	}
	rows = append(rows, pair(w, caption, muted.Render(fmt.Sprintf("%d/%d", m.cursor+1, len(m.tasks)))))
	for _, line := range description[:min(3, len(description))] {
		rows = append(rows, "  "+line)
	}
	help := "↑↓ 移动   空格 勾选   → 设置   Tab 换组   Enter 预览   Esc 退出"
	if w < lip.Width(help) {
		help = "↑↓移 空格选 →设 Enter预览 Esc退出"
	}
	return rows, help
}

func button(label string, focus bool) string {
	if focus {
		return active.Render(" " + label + " ")
	}
	return muted.Render(" " + label + " ")
}
func taskName(t engine.Task) string {
	if t.Value == "" {
		return t.Name
	}
	return t.Name + "  ·  " + safe(t.Value)
}

func (m *model) review(w, h int) ([]string, string) {
	action, prompt := "开始执行", "确认后以 root 身份按顺序应用，遇错停止。"
	if m.dry {
		action, prompt = "开始预演", "仅校验任务参数，系统变更将跳过。"
	}
	rows := []string{pair(w, strong.Render("确认计划"), accent.Render(fmt.Sprintf("%d 项任务", len(m.plan)))), warning.Render(prompt), ""}
	start, end := visible(len(m.plan), m.current, h-8)
	for i := start; i < end; i++ {
		line := "  " + taskName(m.plan[i])
		if i == m.current {
			line = cursor.Render(pair(w, "▸ "+taskName(m.plan[i]), fmt.Sprintf("%d/%d ", i+1, len(m.plan))))
		}
		rows = append(rows, line)
	}
	for len(rows) < h-5 {
		rows = append(rows, "")
	}
	desc := strings.Split(ansi.Wrap(m.plan[m.current].Detail, w, ""), "\n")
	rows = append(rows, desc[:min(len(desc), 3)]...)
	for len(rows) < h-1 {
		rows = append(rows, "")
	}
	rows = append(rows, button("返回修改", !m.confirm)+"    "+button(action, m.confirm))
	return rows, "↑↓ 详情  ←→ 切换  Enter 确认  Esc 返回"
}

func (m *model) progress(w, h int) ([]string, string) {
	completed, total := m.current, len(m.plan)
	title := accent.Render("正在初始化")
	help := "Tab 展开日志   Esc 在当前任务后停止"
	if m.expanded {
		help = "Tab 收起日志   Esc 在当前任务后停止"
	}
	if m.stopping {
		title = warning.Render("将在当前任务后停止")
		help = "Esc 继续后续任务"
	}
	if m.stage == result {
		title = accent.Render("初始化完成")
		help = "Tab 切换日志   Enter 退出"
		if m.dry {
			title = accent.Render("预演完成 · 参数校验通过")
			help = "Esc 返回修改   Enter 退出"
		}
		if m.failure != nil {
			title = warning.Render("执行已停止")
		}
	}
	duration := m.elapsed
	if m.stage == running {
		duration = time.Since(m.started)
		if m.dry {
			title = accent.Render("正在校验参数")
		}
	}
	duration = duration.Truncate(time.Second)
	rows := []string{pair(w, title, muted.Render(fmt.Sprintf("%d/%d  %s", completed, total, duration)))}
	filled := (w - 7) * completed / total
	rows = append(rows, accent.Render(strings.Repeat("━", filled))+divider.Render(strings.Repeat("━", w-7-filled))+fmt.Sprintf("  %3d%%", 100*completed/total), "")
	room := h - 7
	if m.expanded {
		room = 1
	}
	start, end := visible(total, min(completed, total-1), room)
	for i := start; i < end; i++ {
		mark := muted.Render("○")
		switch {
		case m.skipped[i]:
			mark = muted.Render("– 已跳过")
		case i < completed:
			mark = accent.Render("✓")
		case i == completed && m.stopping && m.stage == result:
			mark = muted.Render("○")
		case i == completed && m.failure != nil:
			mark = warning.Render("×")
		case i == completed:
			mark = accent.Render(string([]rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")[m.frame%10]))
		}
		rows = append(rows, "  "+mark+"  "+taskName(m.plan[i]))
	}
	if m.dry {
		rows = append(rows, "", muted.Render("预演仅检查参数，实际执行时由系统命令验证服务。"))
		return rows, help
	}
	if m.failure != nil {
		rows = append(rows, warning.Render(safe(m.failure.Error())))
	}
	if m.session != nil {
		rows = append(rows, muted.Render(m.session.Dir+"/run.log"))
		lines := max(0, h-len(rows))
		for _, line := range m.logs[max(0, len(m.logs)-lines):] {
			rows = append(rows, muted.Render(safe(line)))
		}
	}
	return rows, help
}
