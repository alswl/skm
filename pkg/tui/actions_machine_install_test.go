package tui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alswl/skm/skm/pkg/common"
	"github.com/alswl/skm/skm/pkg/services"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/require"
)

func TestMachineInstallByOverlappingTags(t *testing.T) {
	m := newTestModel(t)
	projects := map[string]string{}
	for i := 0; i < 20; i++ {
		id := fmt.Sprintf("d%02d", i)
		project := filepath.Join(t.TempDir(), id)
		out, err := exec.Command("git", "init", "-q", project).CombinedOutput()
		require.NoError(t, err, string(out))
		var tags []string
		if i < 15 {
			tags = append(tags, "team")
		}
		if i >= 5 {
			tags = append(tags, "extra")
		}
		require.NoError(t, m.svc.RegisterDirectories(t.Context(), map[string]string{id: project}, tags))
		projects[id] = project
	}
	m.openMachineDirectories()
	scan := m.acceptMachineDirectories(m.machinePending().(machineDirectoriesMsg))
	m.acceptMachineScan(scan().(machineScanMsg))
	m.openMachineInstallSkills()
	require.NotNil(t, m.picker)
	require.Len(t, m.picker.Items, 2)
	m.picker.OnConfirm(m.picker.Items)
	require.Equal(t, "installation scope", m.picker.Title)
	m.picker.OnConfirm(m.picker.Items[1:2])
	require.Equal(t, "select tags", m.picker.Title)
	m.picker.OnConfirm(m.picker.Items)
	require.Equal(t, "select clients", m.picker.Title)
	m.picker.OnConfirm(m.picker.Items)
	msg := m.machinePending().(machineInstallPlanMsg)
	require.NoError(t, msg.err)
	require.Len(t, msg.plan.Directories, 20)
	require.Len(t, msg.plan.Items, 80)
	m.acceptMachineInstallPlan(msg)
	require.Contains(t, m.confirm.Prompt, "blocked 80")
	m.handleConfirmKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("g")})
	msg = m.machinePending().(machineInstallPlanMsg)
	require.NoError(t, msg.err)
	m.acceptMachineInstallPlan(msg)
	require.NotNil(t, m.confirm)
	require.Contains(t, m.confirm.Prompt, "80 locations across 20 directories")
	require.Contains(t, m.confirm.Prompt, "extra, team")
	for _, project := range projects {
		require.NotContains(t, m.confirm.Prompt, project)
	}
	require.Equal(t, 80, strings.Count(strings.TrimSpace(m.confirm.Diff), "\n")+1)
	m.confirm.OnYes()
	done := m.machinePending().(machineInstallDoneMsg)
	require.NoError(t, done.err)
	require.Len(t, done.result.Items, 80)
	for _, item := range done.result.Items {
		require.Equal(t, "installed", item.Status)
	}
	for _, project := range projects {
		for _, client := range []string{".agents", ".claude"} {
			for _, skill := range []string{"skill-a", "skill-b"} {
				_, err := os.Readlink(filepath.Join(project, client, "skills", skill))
				require.NoError(t, err)
			}
		}
	}
}

func TestMachineInstallRejectsEmptyDirectorySelection(t *testing.T) {
	m := newTestModel(t)
	m.machine.open = true
	m.requestMachineInstallPlan(services.MachineBatchRequest{Skills: []string{"skill-a"}, Targets: []string{"codex"}, Tags: []string{"empty"}})
	msg := m.machinePending().(machineInstallPlanMsg)
	require.NoError(t, msg.err)
	require.Empty(t, msg.plan.Directories)
	m.acceptMachineInstallPlan(msg)
	require.Nil(t, m.confirm)
	require.ErrorContains(t, m.machine.err, "no directories match")
}

func TestMachineInstallReportsConflictAndContinues(t *testing.T) {
	m := newTestModel(t)
	project := filepath.Join(t.TempDir(), "project")
	output, err := exec.Command("git", "init", "-q", project).CombinedOutput()
	require.NoError(t, err, string(output))
	require.NoError(t, m.svc.RegisterDirectories(t.Context(), map[string]string{"project": project}, []string{"team"}))
	occupied := filepath.Join(project, ".agents", "skills", "skill-a")
	require.NoError(t, os.MkdirAll(filepath.Dir(occupied), 0o755))
	require.NoError(t, os.WriteFile(occupied, []byte("outside"), 0o644))
	m.openMachineDirectories()
	scan := m.acceptMachineDirectories(m.machinePending().(machineDirectoriesMsg))
	m.acceptMachineScan(scan().(machineScanMsg))
	m.requestMachineInstallPlan(services.MachineBatchRequest{Skills: []string{"skill-a"}, Targets: []string{"codex", "claude"}, Tags: []string{"team"}, AllowUnignored: true})
	preview := m.machinePending().(machineInstallPlanMsg)
	require.NoError(t, preview.err)
	m.acceptMachineInstallPlan(preview)
	require.Contains(t, m.confirm.Prompt, "blocked 1")
	m.handleConfirmKey(runeKey('y'))
	done := m.machinePending().(machineInstallDoneMsg)
	require.NoError(t, done.err)
	statuses := map[string]string{}
	for _, item := range done.result.Items {
		statuses[item.Target] = item.Status
	}
	require.Equal(t, "conflict", statuses["codex"])
	require.Equal(t, "installed", statuses["claude"])
	data, err := os.ReadFile(occupied)
	require.NoError(t, err)
	require.Equal(t, "outside", string(data))
	scan = m.acceptMachineInstallDone(done)
	require.NotNil(t, scan)
	require.Contains(t, m.machine.result, "preview the remaining work")
	require.NoError(t, os.Remove(occupied))
	t.Run("new install cancels queued preview", func(t *testing.T) {
		m.Update(runeKey('v'))
		require.True(t, m.machine.retryPreviewPending)
		m.Update(runeKey('i'))
		require.NotNil(t, m.picker)
		require.Equal(t, "select skills", m.picker.Title)

		_, retry := m.Update(scan())
		if retry != nil {
			m.Update(retry())
		}
		m.Update(tea.KeyMsg{Type: tea.KeyEsc})
		require.Nil(t, m.picker)
		require.Nil(t, m.confirm, "cancel must return to the directory page")
		require.Contains(t, m.View(), "preview the remaining work")
	})
	m.handleMachineKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("v")})
	retry := m.machinePending().(machineInstallPlanMsg)
	require.NoError(t, retry.err)
	statuses = map[string]string{}
	for _, item := range retry.plan.Items {
		statuses[item.Target] = item.Status
	}
	require.Equal(t, "unignored", statuses["codex"])
	require.Equal(t, "installed", statuses["claude"])
}

func TestMachineInstallCanRepreviewStalePlan(t *testing.T) {
	m := newTestModel(t)
	project := filepath.Join(t.TempDir(), "project")
	output, err := exec.Command("git", "init", "-q", project).CombinedOutput()
	require.NoError(t, err, string(output))
	require.NoError(t, m.svc.RegisterDirectories(t.Context(), map[string]string{"project": project}, []string{"team"}))
	m.openMachineDirectories()
	scan := m.acceptMachineDirectories(m.machinePending().(machineDirectoriesMsg))
	m.acceptMachineScan(scan().(machineScanMsg))
	m.requestMachineInstallPlan(services.MachineBatchRequest{Skills: []string{"skill-a"}, Targets: []string{"codex"}, Tags: []string{"team"}, AllowUnignored: true})
	preview := m.machinePending().(machineInstallPlanMsg)
	require.NoError(t, preview.err)
	m.acceptMachineInstallPlan(preview)
	occupied := filepath.Join(project, ".agents", "skills", "skill-a")
	require.NoError(t, os.MkdirAll(filepath.Dir(occupied), 0o755))
	require.NoError(t, os.WriteFile(occupied, []byte("outside"), 0o644))
	m.confirm.OnYes()
	done := m.machinePending().(machineInstallDoneMsg)
	require.ErrorContains(t, done.err, "stale")
	m.acceptMachineInstallDone(done)
	require.Contains(t, m.machineView(), "preview again")
	m.handleMachineKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("v")})
	refreshed := m.machinePending().(machineInstallPlanMsg)
	require.NoError(t, refreshed.err)
	require.Equal(t, "conflict", refreshed.plan.Items[0].Status)
}

func TestUnifiedInstallFromSkillKeepsOriginAndLocalPreference(t *testing.T) {
	m := newTestModel(t)
	m.svc.Cfg.UserSkillInstallLocalOnly = true
	m.openDetail()
	m.handleKey(runeKey('i'))
	m.acceptMachineDirectories(m.machinePending().(machineDirectoriesMsg))
	require.Equal(t, "installation scope", m.picker.Title)
	m.handlePickerKey(tea.KeyMsg{Type: tea.KeyEnter}) // User
	require.Equal(t, "select clients", m.picker.Title)
	for i := range m.picker.Items {
		m.picker.Items[i].Checked = m.picker.Items[i].Value == "t"
	}
	m.handlePickerKey(tea.KeyMsg{Type: tea.KeyEnter})
	msg := m.machinePending().(machineInstallPlanMsg)
	require.NoError(t, msg.err)
	require.True(t, msg.plan.Request.LocalOnly)
	m.acceptMachineInstallPlan(msg)
	require.Contains(t, m.confirm.Prompt, "Local only")
	m.handleConfirmKey(runeKey('w'))
	msg = m.machinePending().(machineInstallPlanMsg)
	require.NoError(t, msg.err)
	require.False(t, msg.plan.Request.LocalOnly)
	m.acceptMachineInstallPlan(msg)
	require.Contains(t, m.confirm.Prompt, "New installation declarations: 1")
	m.handleConfirmKey(runeKey('w'))
	msg = m.machinePending().(machineInstallPlanMsg)
	require.NoError(t, msg.err)
	m.acceptMachineInstallPlan(msg)
	m.handleConfirmKey(runeKey('y'))
	done := m.machinePending().(machineInstallDoneMsg)
	require.NoError(t, done.err)
	m.acceptMachineInstallDone(done)
	require.True(t, m.showDetail)
	require.False(t, m.machine.open)
	target, ok := m.svc.Installer.TargetByName("t")
	require.True(t, ok)
	require.FileExists(t, filepath.Join(target.Path, "skill-a", "SKILL.md"))
	declarations, err := m.svc.ListMachineDeclarations()
	require.NoError(t, err)
	require.Empty(t, declarations)
}

func TestMachineInstallDirectoryScope(t *testing.T) {
	for _, id := range []string{"a", "c"} {
		t.Run(id, func(t *testing.T) {
			m, projects := directoryInstallFixture(t)
			for m.machineScope() != id {
				scan := m.handleMachineKey(runeKey('j'))
				require.NotNil(t, scan)
				m.acceptMachineScan(scan().(machineScanMsg))
			}
			enter := tea.KeyMsg{Type: tea.KeyEnter}
			back := tea.KeyMsg{Type: tea.KeyBackspace}
			start := func() {
				m.handleMachineKey(runeKey('i'))
				require.Equal(t, "select skills", m.picker.Title)
				m.handlePickerKey(tea.KeyMsg{Type: tea.KeySpace})
				m.handlePickerKey(enter)
				require.Equal(t, "installation scope", m.picker.Title)
				require.Equal(t, "current directory ("+id+")", m.picker.Items[m.picker.Cursor].Label)
			}
			preview := func() *services.MachineBatchPlan {
				m.handlePickerKey(enter)
				require.Equal(t, "select clients", m.picker.Title)
				m.handlePickerKey(tea.KeyMsg{Type: tea.KeySpace})
				m.handlePickerKey(enter)
				msg := m.machinePending().(machineInstallPlanMsg)
				require.NoError(t, msg.err)
				m.acceptMachineInstallPlan(msg)
				return msg.plan
			}
			assertDisk := func(installed bool) {
				t.Helper()
				for dir, path := range projects {
					link := filepath.Join(path, ".agents", "skills", "skill-a")
					if installed && dir == id {
						require.FileExists(t, filepath.Join(link, "SKILL.md"))
						_, err := os.Readlink(link)
						require.NoError(t, err)
					} else {
						require.NoDirExists(t, filepath.Join(path, ".agents"))
					}
					require.NoDirExists(t, filepath.Join(path, ".claude"))
				}
				declarations, err := m.svc.ListMachineDeclarations()
				require.NoError(t, err)
				if installed {
					require.Equal(t, []common.Installation{{
						Skill: "skills/local/skill-a", Target: "codex",
						Scope: common.InstallationScope{Kind: "directory", Name: id},
					}}, declarations)
				} else {
					require.Empty(t, declarations)
				}
			}
			start()
			m.handlePickerKey(enter)
			m.handlePickerKey(back)
			require.Equal(t, "installation scope", m.picker.Title)
			m.handlePickerKey(back)
			require.Equal(t, "select skills", m.picker.Title)
			require.Len(t, m.picker.Selection(), 1)
			m.handlePickerKey(enter)
			m.handlePickerKey(runeKey('j'))
			m.handlePickerKey(enter)
			require.Equal(t, "select tags", m.picker.Title)
			require.Empty(t, m.picker.Selection())
			m.handlePickerKey(back)
			require.Equal(t, "installation scope", m.picker.Title)
			plan := preview()
			require.Equal(t, []string{id}, plan.Request.Directories)
			require.Empty(t, plan.Request.Tags)
			require.Len(t, plan.Items, 1)
			require.Equal(t, id, plan.Items[0].Directory)
			require.Len(t, plan.Declarations, 1)
			require.Equal(t, common.InstallationScope{Kind: "directory", Name: id}, plan.Declarations[0].Install.Scope)
			require.Contains(t, m.View(), "1 locations across 1 directories")
			require.Contains(t, m.View(), "New installation declarations: 1")
			m.handleConfirmKey(runeKey('d'))
			require.Contains(t, m.View(), "Installation declarations")
			require.Contains(t, m.View(), "new  codex  directory:"+id+"  skills/local/skill-a")
			require.Contains(t, m.View(), "/.agents/skills/skill-a")
			assertDisk(false)

			m.handleConfirmKey(tea.KeyMsg{Type: tea.KeyEsc})
			require.True(t, m.machine.open)
			require.Equal(t, id, m.machineScope())
			assertDisk(false)

			start()
			preview()
			m.handleConfirmKey(runeKey('g'))
			msg := m.machinePending().(machineInstallPlanMsg)
			require.NoError(t, msg.err)
			m.acceptMachineInstallPlan(msg)
			assertDisk(false)
			m.handleConfirmKey(runeKey('y'))
			done := m.machinePending().(machineInstallDoneMsg)
			require.NoError(t, done.err)
			require.Len(t, done.result.Items, 1)
			require.Equal(t, "installed", done.result.Items[0].Status)
			scan := m.acceptMachineInstallDone(done)
			m.acceptMachineScan(scan().(machineScanMsg))
			require.True(t, m.machine.open)
			require.Equal(t, id, m.machineScope())
			assertDisk(true)

			start()
			preview()
			require.Contains(t, m.View(), "New installation declarations: 0")
			m.handleConfirmKey(runeKey('d'))
			require.Contains(t, m.View(), "existing  codex  directory:"+id+"  skills/local/skill-a")
			m.handleConfirmKey(tea.KeyMsg{Type: tea.KeyEsc})
			assertDisk(true)
		})
	}
}

func TestMachineInstallDirectoryTagScope(t *testing.T) {
	for _, origin := range []string{"unfiltered", "filtered"} {
		t.Run(origin, func(t *testing.T) {
			m, projects := directoryInstallFixture(t)
			enter := tea.KeyMsg{Type: tea.KeyEnter}
			space := tea.KeyMsg{Type: tea.KeySpace}
			if origin == "filtered" {
				m.handleMachineKey(runeKey('f'))
				m.handleMachineKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("shared")})
				scan := m.handleMachineKey(enter)
				m.acceptMachineScan(scan().(machineScanMsg))
			}
			scan := m.handleMachineKey(runeKey('j'))
			m.acceptMachineScan(scan().(machineScanMsg))
			require.Equal(t, "a", m.machineScope())
			m.handleMachineKey(runeKey('i'))
			m.handlePickerKey(space)
			m.handlePickerKey(enter)
			if origin == "unfiltered" {
				require.Equal(t, "installation scope", m.picker.Title)
				m.handlePickerKey(runeKey('j'))
				m.handlePickerKey(enter)
				require.Empty(t, m.picker.Selection())
				m.handlePickerKey(space)
			}
			require.Equal(t, "select tags", m.picker.Title)
			require.True(t, m.picker.Items[m.picker.Cursor].Checked)
			require.Equal(t, "shared", m.picker.Items[m.picker.Cursor].Value)
			m.handlePickerKey(enter)
			require.Equal(t, "select clients", m.picker.Title)
			m.handlePickerKey(space)
			m.handlePickerKey(enter)
			msg := m.machinePending().(machineInstallPlanMsg)
			require.NoError(t, msg.err)
			require.Empty(t, msg.plan.Request.Directories)
			require.Equal(t, []string{"shared"}, msg.plan.Request.Tags)
			require.Len(t, msg.plan.Items, 2)
			require.Equal(t, "a", msg.plan.Items[0].Directory)
			require.Equal(t, "b", msg.plan.Items[1].Directory)
			require.Len(t, msg.plan.Declarations, 1)
			require.Equal(t, common.InstallationScope{Kind: "tag", Name: "shared"}, msg.plan.Declarations[0].Install.Scope)
			m.acceptMachineInstallPlan(msg)
			require.Contains(t, m.View(), "2 locations across 2 directories (tags shared)")
			require.Contains(t, m.View(), "New installation declarations: 1")
			m.handleConfirmKey(tea.KeyMsg{Type: tea.KeyEsc})
			declarations, err := m.svc.ListMachineDeclarations()
			require.NoError(t, err)
			require.Empty(t, declarations)
			for _, path := range projects {
				require.NoDirExists(t, filepath.Join(path, ".agents"))
			}
		})
	}
}

func directoryInstallFixture(t *testing.T) (model, map[string]string) {
	t.Helper()
	m := newTestModel(t)
	root := t.TempDir()
	projects := map[string]string{}
	for _, id := range []string{"a", "b", "c"} {
		project := filepath.Join(root, id)
		out, err := exec.Command("git", "init", "-q", project).CombinedOutput()
		require.NoError(t, err, string(out))
		var tags []string
		if id != "c" {
			tags = []string{"shared"}
		}
		require.NoError(t, m.svc.RegisterDirectories(t.Context(), map[string]string{id: project}, tags))
		projects[id] = project
	}
	m.openMachineDirectories()
	scan := m.acceptMachineDirectories(m.machinePending().(machineDirectoriesMsg))
	m.acceptMachineScan(scan().(machineScanMsg))
	return m, projects
}

func TestMachineInstallAcceptsCompletionAfterImmediateNavigation(t *testing.T) {
	m, projects := directoryInstallFixture(t)
	scan := m.handleMachineKey(runeKey('j'))
	m.acceptMachineScan(scan().(machineScanMsg))
	m.requestMachineInstallPlan(services.MachineBatchRequest{
		Skills: []string{"skill-a"}, Targets: []string{"codex"}, Directories: []string{"a"}, AllowUnignored: true,
	})
	m.acceptMachineInstallPlan(m.machinePending().(machineInstallPlanMsg))
	_, apply := m.Update(runeKey('y'))
	require.NotNil(t, apply)
	require.Contains(t, m.View(), "Applying installation")
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 32})
	require.Equal(t, 110, m.width)
	for _, key := range []rune{'j', 'k', 'j', 'i'} {
		m.Update(runeKey(key))
	}
	done := apply().(machineInstallDoneMsg)
	require.NoError(t, done.err)
	require.FileExists(t, filepath.Join(projects["a"], ".agents", "skills", "skill-a", "SKILL.md"))
	_, refresh := m.update(done)
	require.NotNil(t, refresh, "the accepted Apply completion must refresh the source row")
	m.Update(refresh())
	require.Equal(t, "a", m.machineScope())
	require.Contains(t, m.View(), "a  codex  skills/local/skill-a  installed")
	_, scan = m.Update(runeKey('j'))
	require.NotNil(t, scan)
	require.Equal(t, "b", m.machineScope())
	_, scan = m.Update(runeKey('j'))
	require.NotNil(t, scan, "normal in-flight scans still allow navigation")
	require.Equal(t, "c", m.machineScope())
}

func TestMachineInstallIgnoresReentryDuringPreview(t *testing.T) {
	m, _ := directoryInstallFixture(t)
	scan := m.handleMachineKey(runeKey('j'))
	m.acceptMachineScan(scan().(machineScanMsg))
	m.requestMachineInstallPlan(services.MachineBatchRequest{
		Skills: []string{"skill-a"}, Targets: []string{"codex"}, Directories: []string{"a"},
	})
	preview := m.machinePending
	m.machinePending = nil
	m.Update(runeKey('i'))
	require.Nil(t, m.picker, "the in-flight preview must own the install flow")
	m.Update(preview())
	require.Contains(t, m.View(), "directories a")
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	require.Nil(t, m.confirm)
	require.Equal(t, "a", m.machineScope())
}
