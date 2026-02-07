//go:build darwin

package main

import (
	"errors"
	"fmt"
	"os/user"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type model struct {
	width  int
	height int

	currentUser string
	denylist    map[string]struct{}

	table table.Model
	help  help.Model
	keys  keyMap

	listenersAll  []Listener
	listenersView []Listener

	loopbackOnly bool
	filterQuery  string
	filterInput  textinput.Model
	filterActive bool
	marked       map[string]struct{}

	lastRefresh  time.Time
	refreshing   bool
	scanInFlight bool
	statusMsg    string
	statusIsErr  bool
	cmdlineCache map[int]cmdlineCacheEntry
	psPending    map[int]struct{}

	confirm confirmState
}

type cmdlineCacheEntry struct {
	cmdline string
	ok      bool
}

type confirmAction int

const (
	confirmNone confirmAction = iota
	confirmKillSelected
	confirmForceKillSelected
	confirmKillMarked
	confirmForceKillMarked
	confirmKillAll
)

type confirmState struct {
	active  bool
	action  confirmAction
	sig     syscall.Signal
	targets []KillTarget
	title   string
	body    string
}

func newModel() (model, error) {
	u, err := user.Current()
	if err != nil {
		return model{}, err
	}

	ti := textinput.New()
	ti.Prompt = ""
	ti.Placeholder = "type to filter…"
	ti.CharLimit = 200

	m := model{
		currentUser:  u.Username,
		denylist:     defaultDenylist(),
		keys:         newKeyMap(),
		help:         help.New(),
		cmdlineCache: map[int]cmdlineCacheEntry{},
		psPending:    map[int]struct{}{},
		filterInput:  ti,
		marked:       map[string]struct{}{},
		refreshing:   true,
		scanInFlight: true,
	}

	m.table = newListenerTable(0, 0)

	m.setStatus("Refreshing…", false)
	return m, nil
}

func (m model) Init() tea.Cmd {
	return tea.Batch(
		tickCmd(),
		scanCmd(m.currentUser, m.denylist),
	)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.help.Width = msg.Width
		m.resizeTable()
		return m, nil

	case tickMsg:
		// Always re-arm tick, but don't auto-refresh while a confirmation modal is active.
		if m.confirm.active || m.filterActive || m.scanInFlight {
			return m, tickCmd()
		}
		m.scanInFlight = true
		return m, tea.Batch(tickCmd(), scanCmd(m.currentUser, m.denylist))

	case scanResultMsg:
		m.refreshing = false
		m.scanInFlight = false
		m.lastRefresh = msg.at
		if msg.err != nil {
			m.setStatus(msg.err.Error(), true)
			// Keep showing the previous list if scan failed.
			return m, nil
		}

		// Preserve selection by (pid,port) when possible.
		prevKey := m.selectedListenerKey()

		m.listenersAll = msg.listeners
		m.pruneMarks()
		m.applyViewFilters(prevKey)
		if m.statusMsg == "" || m.statusMsg == "Refreshing…" {
			m.setStatus(fmt.Sprintf("Found %d listener(s).", len(m.listenersAll)), false)
		}

		// Enrich cmdlines best-effort (cached).
		cmds := m.issuePsForMissingPIDs()
		if len(cmds) > 0 {
			return m, tea.Batch(cmds...)
		}
		return m, nil

	case psResultMsg:
		delete(m.psPending, msg.pid)
		if msg.err == nil {
			m.cmdlineCache[msg.pid] = cmdlineCacheEntry{cmdline: msg.cmdline, ok: true}
		} else {
			// Cache failures too so refresh doesn't hammer ps constantly.
			m.cmdlineCache[msg.pid] = cmdlineCacheEntry{cmdline: "", ok: false}
		}
		prevKey := m.selectedListenerKey()
		m.applyViewFilters(prevKey)
		return m, nil

	case killResultMsg:
		m.confirm = confirmState{}
		m.refreshing = false
		m.scanInFlight = false

		var (
			okCount  int
			errCount int
			errs     []string
		)
		for _, r := range msg.results {
			if r.err == nil {
				okCount++
				continue
			}
			errCount++
			errs = append(errs, fmt.Sprintf("pid %d: %v", r.pid, r.err))
		}

		if errCount == 0 {
			m.setStatus(fmt.Sprintf("Sent %s to %d process(es).", signalName(msg.sig), okCount), false)
		} else {
			sort.Strings(errs)
			preview := strings.Join(errs, "; ")
			m.setStatus(fmt.Sprintf("Sent %s to %d process(es), %d error(s): %s", signalName(msg.sig), okCount, errCount, preview), true)
		}

		// Refresh after kill attempt.
		m.refreshing = true
		m.scanInFlight = true
		return m, scanCmd(m.currentUser, m.denylist)

	case openResultMsg:
		if msg.err != nil {
			m.setStatus(msg.err.Error(), true)
		} else {
			m.setStatus("Opened in browser.", false)
		}
		return m, nil

	case tea.KeyMsg:
		// Confirmation modal keys.
		if m.confirm.active {
			switch msg.String() {
			case "y", "Y":
				if len(m.confirm.targets) == 0 {
					m.confirm = confirmState{}
					m.setStatus("Nothing to kill.", true)
					return m, nil
				}
				return m, killCmd(m.confirm.targets, m.confirm.sig, m.currentUser, m.denylist)
			case "n", "N", "esc":
				m.confirm = confirmState{}
				m.setStatus("Cancelled.", false)
				return m, nil
			case "q", "ctrl+c":
				return m, tea.Quit
			default:
				return m, nil
			}
		}

		// Filter input mode keys.
		if m.filterActive {
			switch msg.String() {
			case "esc", "enter":
				m.filterActive = false
				m.filterInput.Blur()
				if strings.TrimSpace(m.filterQuery) == "" {
					m.setStatus("Filter cleared.", false)
				} else {
					m.setStatus("Filter applied.", false)
				}
				return m, nil
			case "ctrl+c":
				return m, tea.Quit
			default:
				prevKey := m.selectedListenerKey()
				var cmd tea.Cmd
				m.filterInput, cmd = m.filterInput.Update(msg)
				m.filterQuery = m.filterInput.Value()
				m.applyViewFilters(prevKey)
				q := strings.TrimSpace(m.filterQuery)
				if q == "" {
					q = "—"
				}
				m.setStatus(fmt.Sprintf("Filter: %s   (enter/esc to exit)", q), false)
				return m, cmd
			}
		}

		switch {
		case key.Matches(msg, m.keys.Quit):
			return m, tea.Quit

		case key.Matches(msg, m.keys.Refresh):
			if m.scanInFlight {
				m.setStatus("Refresh already in progress.", false)
				return m, nil
			}
			m.refreshing = true
			m.scanInFlight = true
			m.setStatus("Refreshing…", false)
			return m, scanCmd(m.currentUser, m.denylist)

		case key.Matches(msg, m.keys.Filter):
			m.filterActive = true
			m.filterInput.SetValue(m.filterQuery)
			m.filterInput.Focus()
			m.setStatus("Filter mode: type to filter, enter/esc to exit (ctrl+c to quit)", false)
			return m, nil

		case key.Matches(msg, m.keys.ClearFilter):
			if strings.TrimSpace(m.filterQuery) == "" {
				m.setStatus("Filter already empty.", false)
				return m, nil
			}
			prevKey := m.selectedListenerKey()
			m.filterQuery = ""
			m.filterInput.SetValue("")
			m.applyViewFilters(prevKey)
			m.setStatus("Filter cleared.", false)
			return m, nil

		case key.Matches(msg, m.keys.LoopbackOnly):
			prevKey := m.selectedListenerKey()
			m.loopbackOnly = !m.loopbackOnly
			m.applyViewFilters(prevKey)
			if m.loopbackOnly {
				m.setStatus("Loopback-only filter: ON", false)
			} else {
				m.setStatus("Loopback-only filter: OFF", false)
			}
			return m, nil

		case key.Matches(msg, m.keys.Mark):
			l, ok := m.selectedListener()
			if !ok {
				m.setStatus("No selection.", true)
				return m, nil
			}
			k := l.Key()
			if m.isMarked(k) {
				delete(m.marked, k)
				m.setStatus(fmt.Sprintf("Unmarked port %d (pid %d).", l.Port, l.PID), false)
			} else {
				m.marked[k] = struct{}{}
				m.setStatus(fmt.Sprintf("Marked port %d (pid %d).", l.Port, l.PID), false)
			}
			m.rebuildTableRows()
			return m, nil

		case key.Matches(msg, m.keys.ClearMarks):
			if len(m.marked) == 0 {
				m.setStatus("No marks to clear.", false)
				return m, nil
			}
			m.marked = map[string]struct{}{}
			m.rebuildTableRows()
			m.setStatus("Cleared all marks.", false)
			return m, nil

		case key.Matches(msg, m.keys.KillMarked):
			marked := m.markedListeners()
			if len(marked) == 0 {
				m.setStatus("No marked listeners.", true)
				return m, nil
			}
			targets := uniqueTargets(marked)
			m.confirm = confirmForMarked(targets, len(marked), syscall.SIGTERM)
			return m, nil

		case key.Matches(msg, m.keys.ForceKillMarked):
			marked := m.markedListeners()
			if len(marked) == 0 {
				m.setStatus("No marked listeners.", true)
				return m, nil
			}
			targets := uniqueTargets(marked)
			m.confirm = confirmForMarked(targets, len(marked), syscall.SIGKILL)
			return m, nil

		case key.Matches(msg, m.keys.Kill):
			l, ok := m.selectedListener()
			if !ok {
				m.setStatus("No selection.", true)
				return m, nil
			}
			m.confirm = confirmForSelected(l, syscall.SIGTERM)
			return m, nil

		case key.Matches(msg, m.keys.ForceKill):
			l, ok := m.selectedListener()
			if !ok {
				m.setStatus("No selection.", true)
				return m, nil
			}
			m.confirm = confirmForSelected(l, syscall.SIGKILL)
			return m, nil

		case key.Matches(msg, m.keys.KillAll):
			targets := uniqueTargets(m.listenersView)
			if len(targets) == 0 {
				m.setStatus("No safe listeners to kill.", true)
				return m, nil
			}
			m.confirm = confirmForAll(targets, syscall.SIGTERM)
			return m, nil

		case key.Matches(msg, m.keys.Open):
			l, ok := m.selectedListener()
			if !ok {
				m.setStatus("No selection.", true)
				return m, nil
			}
			return m, openCmd(l.Port)

		case key.Matches(msg, m.keys.Help):
			m.help.ShowAll = !m.help.ShowAll
			m.resizeTable()
			return m, nil
		}

		// Delegate navigation to the table.
		var cmd tea.Cmd
		m.table, cmd = m.table.Update(msg)
		return m, cmd
	}

	// Let the table handle non-key messages it cares about.
	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

func (m model) View() string {
	if m.confirm.active {
		return renderConfirmScreen(m)
	}
	return renderMainScreen(m)
}

func (m *model) resizeTable() {
	cols := listenerColumns(m.width)
	m.table.SetColumns(cols)

	headerH := lipgloss.Height(renderHeader(*m))
	statusH := lipgloss.Height(renderStatus(*m))
	footerH := lipgloss.Height(renderFooter(*m))
	pad := 2 // some breathing room

	h := m.height - headerH - statusH - footerH - pad
	if h < 3 {
		h = 3
	}
	m.table.SetHeight(h)
}

func (m *model) setStatus(msg string, isErr bool) {
	m.statusMsg = msg
	m.statusIsErr = isErr
}

func (m *model) applyViewFilters(preserveKey string) {
	m.listenersView = filterListeners(m.listenersAll, m.loopbackOnly, m.filterQuery, m.cmdlineCache)
	m.rebuildTableRows()
	m.restoreSelection(preserveKey)
}

func (m model) isMarked(listenerKey string) bool {
	if listenerKey == "" {
		return false
	}
	_, ok := m.marked[listenerKey]
	return ok
}

func (m model) markedListeners() []Listener {
	if len(m.marked) == 0 || len(m.listenersAll) == 0 {
		return nil
	}
	out := make([]Listener, 0, len(m.marked))
	for _, l := range m.listenersAll {
		if m.isMarked(l.Key()) {
			out = append(out, l)
		}
	}
	return out
}

func (m *model) pruneMarks() {
	if len(m.marked) == 0 {
		return
	}
	present := make(map[string]struct{}, len(m.listenersAll))
	for _, l := range m.listenersAll {
		present[l.Key()] = struct{}{}
	}
	for k := range m.marked {
		if _, ok := present[k]; !ok {
			delete(m.marked, k)
		}
	}
}

func (m model) selectedListener() (Listener, bool) {
	idx := m.table.Cursor()
	if idx < 0 || idx >= len(m.listenersView) {
		return Listener{}, false
	}
	return m.listenersView[idx], true
}

func (m model) selectedListenerKey() string {
	l, ok := m.selectedListener()
	if !ok {
		return ""
	}
	return l.Key()
}

func (m *model) restoreSelection(key string) {
	if key == "" {
		return
	}
	for i, l := range m.listenersView {
		if l.Key() == key {
			m.table.SetCursor(i)
			return
		}
	}
}

func (m *model) rebuildTableRows() {
	rows := make([]table.Row, 0, len(m.listenersView))
	for _, l := range m.listenersView {
		sel := ""
		if m.isMarked(l.Key()) {
			sel = "✓"
		}
		addr := strings.Join(l.Addrs, ",")
		cmdline := ""
		if ent, ok := m.cmdlineCache[l.PID]; ok && ent.ok {
			cmdline = ent.cmdline
		}
		rows = append(rows, table.Row{
			sel,
			strconv.Itoa(l.Port),
			l.Command,
			strconv.Itoa(l.PID),
			addr,
			cmdline,
		})
	}
	m.table.SetRows(rows)
	// Clamp cursor to valid range.
	if len(rows) == 0 {
		m.table.SetCursor(0)
		return
	}
	c := m.table.Cursor()
	if c < 0 {
		m.table.SetCursor(0)
		return
	}
	if c >= len(rows) {
		m.table.SetCursor(len(rows) - 1)
	}
}

func (m *model) issuePsForMissingPIDs() []tea.Cmd {
	var cmds []tea.Cmd
	for _, l := range m.listenersAll {
		if _, cached := m.cmdlineCache[l.PID]; cached {
			continue
		}
		if _, pending := m.psPending[l.PID]; pending {
			continue
		}
		m.psPending[l.PID] = struct{}{}
		cmds = append(cmds, psCmd(l.PID))
	}
	return cmds
}

func confirmForSelected(l Listener, sig syscall.Signal) confirmState {
	action := confirmKillSelected
	title := "Kill selected"
	if sig == syscall.SIGKILL {
		action = confirmForceKillSelected
		title = "Force kill selected"
	}

	return confirmState{
		active:  true,
		action:  action,
		sig:     sig,
		targets: []KillTarget{{PID: l.PID, Command: l.Command, Ports: []int{l.Port}}},
		title:   title,
		body: fmt.Sprintf(
			"%s (pid %d)\nPort %d on %s\n\nConfirm with y, cancel with n/esc.",
			l.Command, l.PID, l.Port, strings.Join(l.Addrs, ","),
		),
	}
}

func confirmForAll(targets []KillTarget, sig syscall.Signal) confirmState {
	return confirmState{
		active:  true,
		action:  confirmKillAll,
		sig:     sig,
		targets: targets,
		title:   "Kill all (safe)",
		body: fmt.Sprintf(
			"This will send %s to %d process(es).\nOnly processes currently shown (already filtered) will be targeted.\n\nConfirm with y, cancel with n/esc.",
			signalName(sig), len(targets),
		),
	}
}

func confirmForMarked(targets []KillTarget, markedListenerCount int, sig syscall.Signal) confirmState {
	action := confirmKillMarked
	title := "Kill marked"
	if sig == syscall.SIGKILL {
		action = confirmForceKillMarked
		title = "Force kill marked"
	}

	return confirmState{
		active:  true,
		action:  action,
		sig:     sig,
		targets: targets,
		title:   title,
		body: fmt.Sprintf(
			"This will send %s to %d process(es) across %d marked listener(s).\n\nConfirm with y, cancel with n/esc.",
			signalName(sig), len(targets), markedListenerCount,
		),
	}
}

func uniqueTargets(listeners []Listener) []KillTarget {
	seen := make(map[int]int, len(listeners)) // pid -> index in targets
	targets := make([]KillTarget, 0, len(listeners))
	for _, l := range listeners {
		if idx, ok := seen[l.PID]; ok {
			targets[idx].Ports = append(targets[idx].Ports, l.Port)
			continue
		}
		seen[l.PID] = len(targets)
		targets = append(targets, KillTarget{PID: l.PID, Command: l.Command, Ports: []int{l.Port}})
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].PID < targets[j].PID })
	return targets
}

func defaultDenylist() map[string]struct{} {
	denied := []string{
		"launchd",
		"mdnsresponder",
		"notifyd",
		"syslogd",
		"windowserver",
		"cfprefsd",
		"opendirectoryd",
		"distnoted",
		"coreaudiod",
	}
	m := make(map[string]struct{}, len(denied))
	for _, d := range denied {
		m[d] = struct{}{}
	}
	return m
}

func signalName(sig syscall.Signal) string {
	switch sig {
	case syscall.SIGTERM:
		return "SIGTERM"
	case syscall.SIGKILL:
		return "SIGKILL"
	default:
		return fmt.Sprintf("signal %d", sig)
	}
}

var errNoSuchSelection = errors.New("no selection")
