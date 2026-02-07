//go:build darwin

package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"
)

var (
	appTitleStyle = lipgloss.NewStyle().Bold(true)

	headerStyle = lipgloss.NewStyle().
			Padding(0, 1).
			BorderStyle(lipgloss.NormalBorder()).
			BorderBottom(true).
			BorderLeft(false).
			BorderRight(false).
			BorderTop(false)

	statusOKStyle  = lipgloss.NewStyle().Padding(0, 1).Foreground(lipgloss.Color("10"))
	statusErrStyle = lipgloss.NewStyle().Padding(0, 1).Foreground(lipgloss.Color("9"))

	baseBoxStyle = lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			Padding(1, 2)
)

func newListenerTable(width, height int) table.Model {
	t := table.New(
		table.WithColumns(listenerColumns(width)),
		table.WithFocused(true),
		table.WithHeight(height),
	)

	s := table.DefaultStyles()
	s.Header = s.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderBottom(true).
		Bold(true)
	s.Selected = s.Selected.
		Foreground(lipgloss.Color("229")).
		Background(lipgloss.Color("57")).
		Bold(false)
	t.SetStyles(s)
	return t
}

func listenerColumns(width int) []table.Column {
	// Reserve a little for borders/padding.
	if width <= 0 {
		width = 100
	}
	selW := 3
	portW := 6
	cmdW := 14
	pidW := 7
	addrW := 18
	// cmdline gets the rest.
	minCmdline := 20

	remaining := width - (selW + portW + cmdW + pidW + addrW) - 10
	if remaining < minCmdline {
		remaining = minCmdline
	}

	return []table.Column{
		{Title: "Sel", Width: selW},
		{Title: "Port", Width: portW},
		{Title: "Command", Width: cmdW},
		{Title: "PID", Width: pidW},
		{Title: "Address", Width: addrW},
		{Title: "Cmdline", Width: remaining},
	}
}

func renderMainScreen(m model) string {
	header := renderHeader(m)
	main := m.table.View()
	status := renderStatus(m)
	footer := renderFooter(m)
	return lipgloss.JoinVertical(lipgloss.Left, header, main, status, footer)
}

func renderConfirmScreen(m model) string {
	header := renderHeader(m)
	footer := renderFooter(m)

	modal := renderConfirmModal(m)

	// Place modal roughly centered in remaining area.
	availH := m.height - lipgloss.Height(header) - lipgloss.Height(footer)
	if availH < 1 {
		availH = 1
	}
	body := lipgloss.Place(m.width, availH, lipgloss.Center, lipgloss.Center, modal)
	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func renderHeader(m model) string {
	last := "—"
	if !m.lastRefresh.IsZero() {
		last = m.lastRefresh.Format("15:04:05")
	}
	total := len(m.listenersAll)
	shown := len(m.listenersView)

	countStr := fmt.Sprintf("%d", shown)
	if m.loopbackOnly || strings.TrimSpace(m.filterQuery) != "" {
		countStr = fmt.Sprintf("%d/%d", shown, total)
	}

	left1 := appTitleStyle.Render("localhost-killer")
	right1 := fmt.Sprintf("Last refresh: %s   Servers: %s", last, countStr)
	line1 := joinLeftRight(m.width, left1, right1)

	loopStr := "off"
	if m.loopbackOnly {
		loopStr = "on"
	}
	left2 := fmt.Sprintf("LoopbackOnly: %s   Marked: %d", loopStr, len(m.marked))

	filterStr := "—"
	if q := strings.TrimSpace(m.filterQuery); q != "" {
		filterStr = q
	}
	if m.filterActive {
		if strings.TrimSpace(m.filterQuery) == "" {
			filterStr = "<type to filter>"
		}
		filterStr += " (editing)"
	}
	right2 := fmt.Sprintf("Filter: %s", filterStr)
	line2 := joinLeftRight(m.width, left2, right2)

	return headerStyle.Render(line1 + "\n" + line2)
}

func renderStatus(m model) string {
	msg := m.statusMsg
	if msg == "" {
		msg = " "
	}
	if m.refreshing {
		msg = "Refreshing…"
	}
	if m.statusIsErr {
		return statusErrStyle.Render(truncateLine(msg, m.width-2))
	}
	return statusOKStyle.Render(truncateLine(msg, m.width-2))
}

func renderFooter(m model) string {
	return lipgloss.NewStyle().Padding(0, 1).Render(m.help.View(m.keys))
}

func renderConfirmModal(m model) string {
	title := m.confirm.title
	if title == "" {
		title = "Confirm"
	}
	body := m.confirm.body
	if body == "" {
		body = "Confirm with y, cancel with n/esc."
	}

	content := lipgloss.JoinVertical(lipgloss.Left,
		lipgloss.NewStyle().Bold(true).Render(title),
		"",
		body,
		"",
		fmt.Sprintf("Time: %s", time.Now().Format("15:04:05")),
	)
	return baseBoxStyle.Render(content)
}

func joinLeftRight(width int, left, right string) string {
	if width <= 0 {
		return left + " " + right
	}
	lw := lipgloss.Width(left)
	rw := lipgloss.Width(right)
	space := width - lw - rw
	if space < 1 {
		// Not enough room; truncate right.
		maxRight := width - lw - 1
		if maxRight < 0 {
			maxRight = 0
		}
		right = truncateLine(right, maxRight)
		return left + " " + right
	}
	return left + strings.Repeat(" ", space) + right
}

func truncateLine(s string, max int) string {
	if max <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= max {
		return s
	}
	rs := []rune(s)
	if len(rs) <= 1 {
		return ""
	}
	// Simple rune-based truncation (good enough for typical cmdlines).
	if max <= 1 {
		return string(rs[:1])
	}
	cut := max - 1
	if cut > len(rs) {
		cut = len(rs)
	}
	return string(rs[:cut]) + "…"
}
