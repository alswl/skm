package tui

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/alswl/skm/skm/pkg/common"
	"github.com/alswl/skm/skm/pkg/services"
	pages "github.com/alswl/skm/skm/pkg/tui/widgets"
	tea "github.com/charmbracelet/bubbletea"
)

type machineInstallPlanMsg struct {
	sequence uint64
	plan     *services.MachineBatchPlan
	err      error
}

type machineInstallDoneMsg struct {
	sequence uint64
	result   *services.MachineBatchResult
	err      error
}

func (m *model) openMachineInstallSkills() {
	m.openMachineInstallSkillsWith(nil)
}

func (m *model) openMachineInstallSkillsWith(skills []string) {
	items := []pages.PickerItem{}
	for _, entry := range m.entries {
		if entry.Kind == common.KindSkill && entry.Status == common.StatusActive {
			ref := m.svc.Repo.RelPath(entry.Path)
			items = append(items, pages.PickerItem{Label: entry.Name, Value: ref, Checked: slices.Contains(skills, ref)})
		}
	}
	if len(items) == 0 {
		m.setStatus("no active skills")
		return
	}
	// A queued retry must not open a confirmation behind this picker.
	m.machine.retryPreviewPending = false
	m.picker = &pages.Picker{Title: "select skills", Hint: "space select  enter next  esc cancel", Items: items, OnConfirm: func(selected []pages.PickerItem) {
		if len(selected) == 0 {
			m.setStatus("no skills selected")
			return
		}
		skills := pickerValues(selected)
		if m.machine.filter != "" {
			m.openMachineInstallTags(services.MachineBatchRequest{Skills: skills})
		} else {
			m.openMachineInstallScope(skills)
		}
	}}
}

func (m *model) openMachineInstallScope(skills []string) {
	items := []pages.PickerItem{{Label: m.translation.Text("user"), Value: "user"}, {Label: m.translation.Text("directory tags"), Value: "tag"}}
	var back func()
	directory := ""
	cursor := 0
	if !m.machine.installFromSkill {
		if m.machine.filter != "" {
			cursor = 1
		} else if directory = m.machineScope(); directory != "" {
			items[0] = pages.PickerItem{Label: m.translation.Format("current directory (%s)", directory), Value: "directory"}
			back = func() { m.openMachineInstallSkillsWith(skills) }
		}
	}
	if m.machine.installFromSkill && m.cursor < len(m.filtered) {
		for _, target := range m.svc.Cfg.Targets {
			if strategy, ok := target.EffectiveStrategy(common.KindSkill); ok && target.AcceptsKind(common.KindSkill) && strategy != common.StrategySkillSymlink {
				items = append(items, pages.PickerItem{Label: m.translation.Text("custom user installs"), Value: "custom"})
				break
			}
		}
	}
	hint := "enter select  esc cancel"
	if back != nil {
		hint = "enter select  backspace previous  esc cancel"
	}
	m.picker = &pages.Picker{Title: "installation scope", Hint: hint, Single: true, Items: items, Cursor: cursor, OnCancel: m.cancelSkillInstall, OnBack: back, OnConfirm: func(selected []pages.PickerItem) {
		if len(selected) == 0 {
			return
		}
		request := services.MachineBatchRequest{Skills: skills}
		switch selected[0].Value {
		case "directory":
			request.Directories = []string{directory}
		case "user":
			request.User = true
			request.LocalOnly = m.svc.Cfg.UserSkillInstallLocalOnly
		case "custom":
			entry := m.filtered[m.cursor]
			m.cancelSkillInstall()
			m.openInstallsPicker(entry)
			return
		case "tag":
			m.openMachineInstallTags(request)
			return
		default:
			return
		}
		m.openMachineInstallTargets(request)
	}}
}

func (m *model) openMachineInstallTags(request services.MachineBatchRequest) {
	counts := map[string]int{}
	for _, directory := range m.machine.allDirectories {
		for _, tag := range directory.Tags {
			counts[tag]++
		}
	}
	tags := make([]string, 0, len(counts))
	for tag := range counts {
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	items := make([]pages.PickerItem, 0, len(tags))
	cursor := 0
	for _, tag := range tags {
		checked := slices.Contains(request.Tags, tag) || (request.Tags == nil && !m.machine.installFromSkill && tag == m.machine.filter)
		if checked {
			cursor = len(items)
		}
		items = append(items, pages.PickerItem{Label: m.translation.Format("%s  (%d directories)", tag, counts[tag]), Value: tag, Checked: checked})
	}
	if len(items) == 0 {
		m.setStatus("no directory tags available")
	}
	m.picker = &pages.Picker{Title: "select tags", Hint: "space select  enter next  [t] tag directories  backspace previous  esc cancel", Items: items, Cursor: cursor, OnCancel: m.cancelSkillInstall,
		OnBack: func() {
			if m.machine.installFromSkill || m.machine.filter == "" {
				m.openMachineInstallScope(request.Skills)
			} else {
				m.openMachineInstallSkillsWith(request.Skills)
			}
		},
		OnAlternate: func() { m.openInstallTagEditor(request) },
		OnConfirm: func(selected []pages.PickerItem) {
			if len(selected) == 0 {
				request.Tags = []string{}
				m.openMachineInstallTags(request)
				m.setStatus("no tags selected")
				return
			}
			request.Tags = pickerValues(selected)
			m.openMachineInstallTargets(request)
		}}
}

func (m *model) openMachineInstallTargets(request services.MachineBatchRequest) {
	items := []pages.PickerItem{}
	if request.User {
		for _, target := range m.svc.Cfg.Targets {
			strategy, ok := target.EffectiveStrategy(common.KindSkill)
			if target.AcceptsKind(common.KindSkill) && ok && strategy == common.StrategySkillSymlink {
				items = append(items, pages.PickerItem{Label: target.Name, Value: target.Name})
			}
		}
	} else {
		items = []pages.PickerItem{{Label: "Codex", Value: "codex"}, {Label: "Claude Code", Value: "claude"}}
	}
	if len(items) == 0 {
		m.cancelSkillInstall()
		m.setStatus("no suitable targets")
		return
	}
	for i, item := range items {
		items[i].Checked = slices.Contains(request.Targets, item.Value) || (request.Targets == nil && len(items) == 1)
	}
	m.picker = &pages.Picker{Title: "select clients", OnCancel: m.cancelSkillInstall, Hint: "space select  enter preview  backspace previous  esc cancel", Items: items,
		OnBack: func() {
			if request.User || len(request.Directories) != 0 {
				m.openMachineInstallScope(request.Skills)
			} else {
				m.openMachineInstallTags(request)
			}
		},
		OnConfirm: func(selected []pages.PickerItem) {
			if len(selected) == 0 {
				m.openMachineInstallTargets(request)
				m.setStatus("no clients selected")
				return
			}
			request.Targets = pickerValues(selected)
			m.requestMachineInstallPlan(request)
		}}
}

func (m *model) requestMachineInstallPlan(request services.MachineBatchRequest) {
	if !m.machine.open {
		return
	}
	svc := m.svc
	m.queueMachinePreview(func(seq uint64) tea.Msg {
		plan, err := svc.PlanMachineBatch(request)
		return machineInstallPlanMsg{sequence: seq, plan: plan, err: err}
	})
	m.machine.installPreviewSeq = m.machine.sequence
	m.machine.retryPreview = func() { m.requestMachineInstallPlan(request) }
}

func (m *model) acceptMachineInstallPlan(msg machineInstallPlanMsg) {
	if !m.machine.open || msg.sequence != m.machine.sequence {
		return
	}
	m.machine.scanning = false
	if msg.err != nil {
		m.machine.err = msg.err
		return
	}
	if msg.plan == nil {
		m.machine.err = fmt.Errorf("empty installation preview")
		return
	}
	plan := *msg.plan
	if !plan.Request.User && len(plan.Directories) == 0 {
		m.machine.err = fmt.Errorf("no directories match the selected scope")
		m.openMachineInstallTags(plan.Request)
		m.setStatus(m.translation.Error(m.machine.err))
		return
	}
	counts := map[string]int{}
	var detail strings.Builder
	for _, item := range plan.Items {
		counts[item.Status]++
		fmt.Fprintf(&detail, "%s  %s  %s  %s", m.translation.Text(installationPreviewStatus(item.Status, plan.Request.AllowUnignored)), item.Target, item.Skill, item.Path)
		if item.Diagnostic != nil {
			fmt.Fprintf(&detail, " · %s", m.translation.Error(item.Diagnostic))
		}
		fmt.Fprintln(&detail)
	}
	installable := counts["install"]
	if plan.Request.AllowUnignored {
		installable += counts["unignored"]
	}
	scope := m.translation.Text("user")
	if len(plan.Request.Tags) != 0 {
		scope = m.translation.Text("tags ") + strings.Join(plan.Request.Tags, ", ")
	} else if len(plan.Request.Directories) != 0 {
		scope = m.translation.Text("directories ") + strings.Join(plan.Request.Directories, ", ")
	}
	prompt := m.translation.Format("Apply %d locations across %d directories (%s)?\nInstall %d · already installed %d · blocked %d", len(plan.Items), len(plan.Directories), scope, installable, counts["installed"], len(plan.Items)-installable-counts["installed"])
	declared := 0
	showDeclarations := len(plan.Request.Directories) != 0 && len(plan.Declarations) != 0
	if showDeclarations {
		detail.WriteString(m.translation.Text("\nInstallation declarations\n"))
	}
	for _, d := range plan.Declarations {
		status := "existing"
		if !d.Exists {
			declared++
			status = "new"
		}
		if showDeclarations {
			install := d.Install
			fmt.Fprintf(&detail, "%s  %s  %s:%s  %s\n", status, install.Target, install.Scope.Kind, install.Scope.Name, install.Skill)
		}
	}
	if plan.Request.LocalOnly {
		prompt += m.translation.Text("\nLocal only · no declarations will be written")
	} else {
		prompt += m.translation.Format("\nNew installation declarations: %d", declared)
	}
	m.confirm = &pages.Confirm{Prompt: prompt, Diff: detail.String(), OnCancel: m.cancelSkillInstall,
		OnBack: func() { m.openMachineInstallTargets(plan.Request) }, OnYes: func() {
			if !m.machine.open || msg.sequence != m.machine.sequence {
				return
			}
			m.machine.sequence++
			m.machine.scanning = true
			m.machine.installApplying = true
			seq, svc, ctx := m.machine.sequence, m.svc, m.ctx
			m.machinePending = func() tea.Msg {
				result, err := svc.ApplyMachineBatch(ctx, plan)
				return machineInstallDoneMsg{sequence: seq, result: result, err: err}
			}
		}}
	if plan.Request.User {
		m.confirm.OnToggleDeclaration = func() {
			if m.machine.open && msg.sequence == m.machine.sequence {
				request := plan.Request
				request.LocalOnly = !request.LocalOnly
				m.requestMachineInstallPlan(request)
			}
		}
	}
	if counts["unignored"] > 0 && !plan.Request.AllowUnignored {
		m.confirm.Prompt += m.translation.Text("\nSome links would appear in git status and are skipped.")
		m.confirm.OnIncludeGitVisible = func() {
			if m.machine.open && msg.sequence == m.machine.sequence {
				request := plan.Request
				request.AllowUnignored = true
				m.requestMachineInstallPlan(request)
			}
		}
	}
}

func installationPreviewStatus(status string, allow bool) string {
	if status != "unignored" {
		return status
	}
	if allow {
		return "install (visible in git status)"
	}
	return "blocked (visible in git status)"
}

func (m *model) canPlanSelectedSkill() bool {
	return m.cursor < len(m.filtered) && m.filtered[m.cursor].Kind == common.KindSkill && m.filtered[m.cursor].Status == common.StatusActive
}

func (m *model) planSelectedSkill() {
	if !m.canPlanSelectedSkill() {
		return
	}
	skill := m.svc.Repo.RelPath(m.filtered[m.cursor].Path)
	m.openMachineDirectories()
	m.machine.requestedSkill = skill
	m.machine.installFromSkill = true
}

func (m *model) cancelSkillInstall() {
	m.machine.installRegistration = nil
	m.machine.tagReturn = nil
	if m.machine.installFromSkill {
		m.machine.open = false
		m.machine.installFromSkill = false
		m.machine.sequence++
	}
}

func (m *model) acceptMachineInstallDone(msg machineInstallDoneMsg) tea.Cmd {
	if !m.machine.open || msg.sequence != m.machine.sequence {
		return nil
	}
	m.machine.installApplying = false
	m.machine.scanning = false
	if msg.err != nil {
		m.machine.err = msg.err
		return nil
	}
	if msg.result == nil {
		m.machine.err = fmt.Errorf("empty installation result")
		return nil
	}
	var result strings.Builder
	partial := false
	for _, item := range msg.result.Items {
		fmt.Fprintf(&result, "%s  %s  %s  %s", item.Directory, item.Target, item.Skill, m.translation.Text(item.Status))
		if item.Error != "" {
			fmt.Fprintf(&result, ": %s", m.translation.ErrorText(item.Error, item.Diagnostic))
		}
		if item.Status != "installed" {
			partial = true
		}
		result.WriteByte('\n')
	}
	if m.machine.installFromSkill && !partial {
		m.cancelSkillInstall()
		m.setStatus(m.translation.Format("Installation complete · %d locations", len(msg.result.Items)))
		if m.showDetail {
			m.startMachineSkillScan()
		}
		return m.scanCmd(scanAfterJob)
	}
	m.machine.result = strings.TrimSpace(result.String())
	retry := m.machine.retryPreview
	cmd := m.startMachineScan()
	if partial && retry != nil {
		m.machine.retryPreview = retry
		m.machine.result += m.translation.Text("\nPress v to preview the remaining work again")
	}
	m.machinePending = m.scanCmd(scanAfterJob)
	return cmd
}

func (m *model) openInstallTagEditor(request services.MachineBatchRequest) {
	items := make([]pages.PickerItem, 0, len(m.machine.allDirectories))
	for _, directory := range m.machine.allDirectories {
		items = append(items, pages.PickerItem{Label: directory.ID, Value: directory.ID})
	}
	resume := func() { m.openMachineInstallTags(request) }
	m.picker = &pages.Picker{Title: "tag directories for installation", Hint: "space select  enter edit  esc back",
		Items: items, OnCancel: resume, OnConfirm: func(selected []pages.PickerItem) {
			if len(selected) > 0 {
				m.machine.tagDirectories = pickerValues(selected)
				m.machine.tagEditing, m.machine.tagInput = true, ""
				m.machine.tagReturn = resume
			} else {
				m.machine.installRegistration = resume
				m.machine.pathEditing, m.machine.pathInput = "discover", ""
			}
		},
	}
	if len(items) == 0 {
		m.picker = nil
		m.machine.installRegistration = resume
		m.machine.pathEditing, m.machine.pathInput = "discover", ""
	}
}
