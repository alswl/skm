package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	pages "github.com/alswl/skm/skm/pkg/tui/widgets"
)

// discoverExternal lists external unmanaged skills in the install targets and
// opens a multi-select modal to adopt them into the repository (replacing each
// with a managed symlink) or delete them after confirmation (key "o",
// FR-038). It also surfaces any provider plugin that failed to load during
// discovery (providers.Registry.LoadFailures(), via Services.ProviderList()):
// previously that was visible only through the CLI's `provider list/validate`
// and never shown in the TUI (FR-003; R3).
func (m *model) discoverExternal() {
	failureMsg := m.providerLoadFailureSummary()
	res := m.svc.Discover("")
	switch {
	case len(res.Found) == 0 && failureMsg != "":
		m.setStatus(failureMsg)
		return
	case len(res.Found) == 0:
		m.setStatus("discover: no external unmanaged skills found")
		return
	case failureMsg != "":
		m.setStatus(failureMsg)
	}
	items := make([]pages.PickerItem, len(res.Found))
	for i, f := range res.Found {
		items[i] = pages.PickerItem{Label: fmt.Sprintf("%s  (%s)", f.Name, f.Path), Value: f.Path}
	}
	m.picker = &pages.Picker{
		Title:     m.translation.Text("discover external skills"),
		Hint:      "[space] toggle  [enter] adopt  [d] delete  [esc/q] cancel",
		Items:     items,
		OnConfirm: m.adoptExternal,
		OnDelete:  m.confirmDeleteExternal,
	}
}

// adoptExternal isolates failures to the affected selected source.
func (m *model) adoptExternal(sel []pages.PickerItem) {
	if len(sel) == 0 {
		m.setStatus("adopt: nothing selected")
		return
	}
	for _, path := range pickerValues(sel) {
		path := path
		m.submitJob(m.translation.Text("adopt ")+filepath.Base(path), func(ctx context.Context) (any, error) {
			res, err := m.svc.AdoptExternal(ctx, path, false)
			if err != nil {
				return nil, err
			}
			return m.translation.Format("adopted %s", res.Name), nil
		})
	}
}

// confirmDeleteExternal asks for confirmation, then deletes the selected
// external skill directories in the background (FR-038, FR-040).
func (m *model) confirmDeleteExternal(sel []pages.PickerItem) {
	if len(sel) == 0 {
		m.setStatus("delete: nothing selected")
		return
	}
	paths := pickerValues(sel)
	m.confirm = &pages.Confirm{
		Prompt: m.translation.Format("Delete %d external skill director(y/ies)? This removes real files.", len(paths)),
		OnYes: func() {
			m.submitJob(m.translation.Format("delete %d external", len(paths)), func(ctx context.Context) (any, error) {
				for _, p := range paths {
					if err := m.svc.DeleteExternal(p); err != nil {
						return nil, err
					}
				}
				return m.translation.Format("deleted %d external skill(s)", len(paths)), nil
			})
		},
	}
}

// providerLoadFailureSummary reports any provider plugins that failed to load
// during discovery (populated at startup, before discoverExternal ever runs),
// so a user running discover — the natural place to look for provider health
// — sees the specific reason instead of only the CLI's `provider
// list`/`validate`.
func (m *model) providerLoadFailureSummary() string {
	var failures []string
	for _, p := range m.svc.ProviderList().Providers {
		if !p.Loaded {
			failures = append(failures, fmt.Sprintf("%s (%s): %s", p.ID, p.Path, m.translation.Error(p.Error)))
		}
	}
	if len(failures) == 0 {
		return ""
	}
	return m.translation.Format("discover: %d provider plugin(s) failed to load — %s", len(failures), strings.Join(failures, "; "))
}

// pickerValues extracts the opaque values from picker items.
func pickerValues(sel []pages.PickerItem) []string {
	out := make([]string, len(sel))
	for i, it := range sel {
		out[i] = it.Value
	}
	return out
}
