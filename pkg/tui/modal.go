package tui

import (
	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	pages "github.com/alswl/skm/skm/pkg/tui/widgets"
)

// handlePickerKey drives the active picker modal.
func (m *model) handlePickerKey(msg tea.KeyMsg) tea.Cmd {
	p := m.picker
	if p.Searchable {
		switch {
		case !p.Searching && msg.String() == "/":
			p.Searching = true
			return nil
		case p.Searching && key.Matches(msg, m.keys.Esc):
			p.Filter("")
			p.Searching = false
			return nil
		case p.Searching && key.Matches(msg, m.keys.Backspace):
			runes := []rune(p.Query)
			if len(runes) > 0 {
				p.Filter(string(runes[:len(runes)-1]))
			}
			return nil
		case p.Searching && msg.Type == tea.KeyRunes:
			p.Filter(p.Query + string(msg.Runes))
			return nil
		}
	}
	switch {
	case key.Matches(msg, m.keys.Backspace) && p.OnBack != nil:
		m.picker = nil
		p.OnBack()
	case msg.String() == "t" && p.OnAlternate != nil:
		m.picker = nil
		p.OnAlternate()
	case key.Matches(msg, m.keys.MoveUp):
		p.MoveCursor(-1)
	case key.Matches(msg, m.keys.MoveDown):
		p.MoveCursor(1)
	case key.Matches(msg, m.keys.Toggle):
		p.ToggleCurrent()
	case key.Matches(msg, m.keys.Enter):
		if len(p.Items) == 0 && (p.Searchable || p.Single) {
			return nil
		}
		sel := p.Selection()
		onConfirm := p.OnConfirm
		m.picker = nil
		if onConfirm != nil {
			onConfirm(sel)
		}
	case key.Matches(msg, m.keys.Delete):
		if p.OnDelete != nil {
			sel := p.Selection()
			onDelete := p.OnDelete
			m.picker = nil
			onDelete(sel)
		}
	case key.Matches(msg, m.keys.Esc), key.Matches(msg, m.keys.Quit):
		m.picker = nil
		if p.OnCancel != nil {
			p.OnCancel()
		}
	}
	return nil
}

// handleConfirmKey drives the active confirmation modal.
func (m *model) handleConfirmKey(msg tea.KeyMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.Backspace) && m.confirm.OnBack != nil:
		back := m.confirm.OnBack
		m.confirm = nil
		back()
	case msg.String() == "p" && m.confirm.OnSetPath != nil:
		setPath := m.confirm.OnSetPath
		m.confirm = nil
		setPath()
	case msg.String() == "w" && m.confirm.OnToggleDeclaration != nil:
		toggle := m.confirm.OnToggleDeclaration
		m.confirm = nil
		toggle()
	case msg.String() == "g" && m.confirm.OnIncludeGitVisible != nil:
		include := m.confirm.OnIncludeGitVisible
		m.confirm = nil
		include()
	case msg.String() == "d" && m.confirm.Diff != "":
		m.confirm.ShowDiff = !m.confirm.ShowDiff
		m.confirm.DiffOffset = 0
	case m.confirm.ShowDiff && key.Matches(msg, m.keys.MoveDown):
		m.confirm.DiffOffset++
	case m.confirm.ShowDiff && key.Matches(msg, m.keys.MoveUp):
		m.confirm.DiffOffset--
	case key.Matches(msg, m.keys.MoveDown):
		m.confirm.PromptOffset++
	case key.Matches(msg, m.keys.MoveUp):
		m.confirm.PromptOffset--
	case key.Matches(msg, m.keys.Yes), key.Matches(msg, m.keys.Enter):
		onYes := m.confirm.OnYes
		m.confirm = nil
		if onYes != nil {
			onYes()
		}
	case key.Matches(msg, m.keys.No), key.Matches(msg, m.keys.Esc), key.Matches(msg, m.keys.Quit):
		cancel := m.confirm.OnCancel
		m.confirm = nil
		if cancel != nil {
			cancel()
		}
	}
	return nil
}

// pickerView renders the active picker as a full-screen framed page.
func (m model) pickerView() string {
	return pages.LocalizedPickerView(m.width, m.height, m.status, m.picker, m.translation)
}

// confirmView renders the active confirmation as a full-screen framed page.
func (m model) confirmView() string {
	return pages.LocalizedConfirmView(m.width, m.height, m.status, m.confirm, m.translation)
}

// framedPage forwards to pages.FramedPage, keeping the remaining root-side
// callers (tasks/targets views, until they move to pages themselves) working
// unchanged.
func (m model) framedPage(title, body, hint string) string {
	return pages.FramedPage(m.width, m.height, m.translation.Text(title), body, m.status, m.translation.Text(hint))
}
