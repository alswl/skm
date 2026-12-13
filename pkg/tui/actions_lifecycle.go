package tui

import (
	"context"

	"github.com/alswl/skm/skm/pkg/common"
	"github.com/alswl/skm/skm/pkg/engines"
	pages "github.com/alswl/skm/skm/pkg/tui/widgets"
)

// archiveSelected archives or unarchives the current entry (key "a"). Archiving
// is destructive-ish (it uninstalls first, FR-013) so it runs behind a
// confirmation; unarchiving is a plain restore. Both run on the queue (FR-042).
func (m *model) archiveSelected() {
	if m.cursor >= len(m.filtered) {
		return
	}
	entry := m.filtered[m.cursor]
	if m.refuseForked(entry, "archive") {
		return
	}
	name, ref := entry.Name, m.svc.Repo.RelPath(entry.Path)
	if entry.Status == common.StatusArchived {
		m.submitJob(m.translation.Text("unarchive ")+name, func(ctx context.Context) (any, error) {
			if _, err := m.svc.Unarchive(ctx, ref, engines.LifecycleOptions{}); err != nil {
				return nil, err
			}
			return m.translation.Text("unarchived ") + name, nil
		})
		return
	}
	m.confirm = &pages.Confirm{
		Prompt: m.translation.Format("Archive %q? It will be uninstalled from all targets first.", name),
		OnYes: func() {
			m.submitJob(m.translation.Text("archive ")+name, func(ctx context.Context) (any, error) {
				if _, err := m.svc.ArchiveWithUninstall(ctx, ref, engines.LifecycleOptions{}); err != nil {
					return nil, err
				}
				return m.translation.Text("archived ") + name, nil
			})
		},
	}
}

// deleteSelected permanently deletes the current entry after confirmation (key
// "d", FR-040). The TUI never deletes a user's real installed file; delete only
// removes a repository entry. The delete runs on the queue (FR-042).
func (m *model) deleteSelected() {
	if m.cursor >= len(m.filtered) {
		return
	}
	entry := m.filtered[m.cursor]
	if m.refuseForked(entry, "delete") {
		return
	}
	name, ref := entry.Name, m.svc.Repo.RelPath(entry.Path)
	m.confirm = &pages.Confirm{
		Prompt: m.translation.Format("Delete %q from the repository permanently?", name),
		OnYes: func() {
			m.submitJob(m.translation.Text("delete ")+name, func(ctx context.Context) (any, error) {
				if _, err := m.svc.Delete(ctx, ref, engines.LifecycleOptions{Force: true}); err != nil {
					return nil, err
				}
				return m.translation.Text("deleted ") + name, nil
			})
		},
	}
}
