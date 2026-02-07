//go:build darwin

package main

import (
	"github.com/charmbracelet/bubbles/key"
)

type keyMap struct {
	Up              key.Binding
	Down            key.Binding
	Refresh         key.Binding
	LoopbackOnly    key.Binding
	Filter          key.Binding
	ClearFilter     key.Binding
	Mark            key.Binding
	ClearMarks      key.Binding
	Kill            key.Binding
	ForceKill       key.Binding
	KillMarked      key.Binding
	ForceKillMarked key.Binding
	KillAll         key.Binding
	Open            key.Binding
	Help            key.Binding
	Quit            key.Binding
}

func newKeyMap() keyMap {
	return keyMap{
		Up:              key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
		Down:            key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
		Refresh:         key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
		LoopbackOnly:    key.NewBinding(key.WithKeys("l"), key.WithHelp("l", "loopback only")),
		Filter:          key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
		ClearFilter:     key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "clear filter")),
		Mark:            key.NewBinding(key.WithKeys(" ", "space"), key.WithHelp("space", "mark")),
		ClearMarks:      key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "clear marks")),
		Kill:            key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "kill (TERM)")),
		ForceKill:       key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "force kill (KILL)")),
		KillMarked:      key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "kill marked")),
		ForceKillMarked: key.NewBinding(key.WithKeys("M"), key.WithHelp("M", "force kill marked")),
		KillAll:         key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "kill all safe")),
		Open:            key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "open in browser")),
		Help:            key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "toggle help")),
		Quit:            key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
	}
}

func (k keyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Refresh, k.LoopbackOnly, k.Filter, k.ClearFilter, k.Mark, k.Kill, k.ForceKill, k.KillMarked, k.KillAll, k.Open, k.Help, k.Quit}
}

func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Up, k.Down},
		{k.Refresh, k.LoopbackOnly, k.Filter, k.ClearFilter, k.Mark, k.ClearMarks},
		{k.Kill, k.ForceKill, k.KillMarked, k.ForceKillMarked, k.KillAll, k.Open},
		{k.Help, k.Quit},
	}
}
