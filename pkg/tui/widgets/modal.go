package widgets

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/alswl/skm/skm/pkg/i18n"
	"github.com/alswl/skm/skm/pkg/tui/components"
)

// PickerItem is one selectable row in a Picker modal.
type PickerItem struct {
	Label         string
	Value         string
	Checked       bool
	Indeterminate bool
}

// Picker is a reusable modal: a multi-select checkbox list (targets,
// discovered skills) or a single-select radio list (provider, kind).
// Selection is confirmed with Enter and cancelled with Esc; OnDelete, when
// set, wires a secondary destructive action (discover delete) to the Delete
// key. (FR-036/037/038)
type Picker struct {
	Title       string
	Prelude     string
	Hint        string
	Items       []PickerItem
	Cursor      int
	Single      bool
	Searchable  bool
	Searching   bool
	Query       string
	allItems    []PickerItem
	OnCancel    func()
	OnBack      func()
	OnAlternate func()
	OnConfirm   func(sel []PickerItem)
	OnDelete    func(sel []PickerItem)
}

func (p *Picker) Filter(query string) {
	if p.allItems == nil {
		p.allItems = append([]PickerItem(nil), p.Items...)
	}
	p.Query = query
	p.Items = nil
	for _, item := range p.allItems {
		if strings.Contains(strings.ToLower(item.Label), strings.ToLower(query)) {
			p.Items = append(p.Items, item)
		}
	}
	p.Cursor = 0
}

// MoveCursor moves the highlighted row by delta, clamped to the item range.
func (p *Picker) MoveCursor(delta int) {
	p.Cursor += delta
	if p.Cursor < 0 {
		p.Cursor = 0
	}
	if p.Cursor > len(p.Items)-1 {
		p.Cursor = len(p.Items) - 1
	}
}

// ToggleCurrent flips the highlighted row's checked state (multi-select only).
func (p *Picker) ToggleCurrent() {
	if p.Single || len(p.Items) == 0 {
		return
	}
	it := &p.Items[p.Cursor]
	if it.Indeterminate {
		it.Indeterminate = false
		it.Checked = true
		return
	}
	it.Checked = !it.Checked
}

// Selection returns the confirmed items: the highlighted one for a radio
// picker, otherwise every checked item.
func (p *Picker) Selection() []PickerItem {
	if p.Single {
		if len(p.Items) == 0 {
			return nil
		}
		return []PickerItem{p.Items[p.Cursor]}
	}
	var out []PickerItem
	for _, it := range p.Items {
		if it.Checked || it.Indeterminate {
			out = append(out, it)
		}
	}
	return out
}

// Confirm is a yes/no modal guarding a destructive action (FR-040).
type Confirm struct {
	Prompt              string
	OnIncludeGitVisible func()
	OnSetPath           func()
	OnBack              func()
	OnToggleDeclaration func()
	OnCancel            func()
	OnYes               func()
	Diff                string
	ShowDiff            bool
	DiffOffset          int
	PromptOffset        int
}

// PickerView renders the active picker as a full-screen framed page.
func PickerView(width, height int, status string, p *Picker) string {
	return LocalizedPickerView(width, height, status, p, i18n.Translator{})
}

// LocalizedPickerView renders picker chrome in the startup language.
func LocalizedPickerView(width, height int, status string, p *Picker, tr i18n.Translator) string {
	inner := maxInt(20, width) - 2
	var body strings.Builder
	hint := tr.Text(p.Hint)
	if p.Searching {
		hint = tr.Format("Search: %s  [enter] select  [esc] clear", p.Query)
	}
	rows := bodyRows(height, frameHintLines(hint, inner))
	if p.Prelude != "" {
		lines := components.SplitLines(lipgloss.NewStyle().Width(inner).Render(p.Prelude))
		lines = lines[:minInt(len(lines), maxInt(0, rows-2))]
		for _, line := range lines {
			body.WriteString(components.FitCell(line, inner, lipgloss.NewStyle()) + "\n")
		}
		rows -= len(lines)
	}
	start := maxInt(0, p.Cursor-rows+1)
	for i := start; i < minInt(len(p.Items), start+rows); i++ {
		it := p.Items[i]
		mark := "[ ]"
		switch {
		case p.Single && it.Checked:
			mark = "(•)"
		case p.Single:
			mark = "( )"
		case it.Indeterminate:
			mark = "[-]"
		case it.Checked:
			mark = "[x]"
		}
		row := mark + " " + it.Label
		if i == p.Cursor {
			body.WriteString(components.FitCell("  ▶ "+row, inner, components.StyleCursor) + "\n")
		} else {
			body.WriteString(components.FitCell("    "+row, inner, lipgloss.NewStyle()) + "\n")
		}
	}
	return FramedPage(width, height, " skm · "+tr.Text(p.Title)+" ", strings.TrimRight(body.String(), "\n"), status, hint)
}

// ConfirmView renders the active confirmation as a full-screen framed page.
func ConfirmView(width, height int, status string, c *Confirm) string {
	return LocalizedConfirmView(width, height, status, c, i18n.Translator{})
}

// LocalizedConfirmView renders confirmation chrome in the startup language.
func LocalizedConfirmView(width, height int, status string, c *Confirm, tr i18n.Translator) string {
	inner := maxInt(20, width) - 2
	wrap := lipgloss.NewStyle().Width(inner)
	hint := tr.Text("[y] yes   [n/esc/q] no")
	if c.Diff != "" {
		hint += tr.Text("   [d] diff")
	}
	text, offset := c.Prompt, c.PromptOffset
	if c.ShowDiff {
		text, offset = c.Diff, c.DiffOffset
		hint = tr.Text("[d] back   [j/k] scroll   [y] apply   [n/esc/q] cancel")
	}
	if c.OnToggleDeclaration != nil {
		hint += tr.Text("  [w] declaration")
	}
	if c.OnIncludeGitVisible != nil {
		hint += tr.Text("  [g] include Git-visible links")
	}
	if c.OnBack != nil {
		hint += tr.Text("  [backspace] previous")
	}
	if c.OnSetPath != nil {
		hint += tr.Text("  [p] set local path")
	}
	lines := components.SplitLines(wrap.Render(text))
	rows := bodyRows(height, frameHintLines(hint, inner))
	if !c.ShowDiff && len(lines) > rows {
		hint += tr.Text("  [j/k] scroll")
		rows = bodyRows(height, frameHintLines(hint, inner))
	}
	offset = maxInt(0, minInt(offset, len(lines)-rows))
	body := strings.Join(lines[offset:minInt(len(lines), offset+rows)], "\n")
	if !c.ShowDiff {
		body = components.StylePrompt.Render(body)
	}
	return FramedPage(width, height, tr.Text(" skm · confirm "), body, status, hint)
}

// FramedPage renders title/body/hint inside the box-drawing frame, matching
// the list and detail pages so modals read as full-screen nnn-style views. It
// also renders status (the same last-action/job-failure line list and detail
// show) so a background job that finishes while a modal is open — tasks,
// targets, target wizard, picker, or confirm — is never invisible (FR-003,
// FR-004, contract §2).
func FramedPage(width, height int, title, body, status, hint string) string {
	w := maxInt(20, width)
	h := maxInt(10, height)
	inner := w - 2
	hints := frameHintLines(hint, inner)
	rows := bodyRows(h, hints)
	var sb strings.Builder
	sb.WriteString(components.FrameTop(inner, title) + "\n")
	for _, l := range components.PadLines(components.SplitLines(body), inner, rows) {
		sb.WriteString("│" + components.FitCell(l, inner, lipgloss.NewStyle()) + "│\n")
	}
	sb.WriteString(components.FrameSep(inner) + "\n")
	sb.WriteString("│" + components.FitCell(status, inner, components.StyleStatusBar) + "│\n")
	sb.WriteString(components.FrameSep(inner) + "\n")
	for _, line := range hints {
		sb.WriteString("│" + components.FitCell(line, inner, components.StyleStatusBar) + "│\n")
	}
	sb.WriteString(components.FrameBottom(inner))
	return sb.String()
}

func frameHintLines(hint string, width int) []string {
	return strings.Split(ansi.Wrap(hint, width, ""), "\n")
}

func bodyRows(height int, hints []string) int {
	return maxInt(1, maxInt(10, height)-5-len(hints))
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
