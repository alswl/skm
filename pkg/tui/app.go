package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	isatty "github.com/mattn/go-isatty"

	"github.com/alswl/skm/skm/pkg/common"
	"github.com/alswl/skm/skm/pkg/i18n"
	"github.com/alswl/skm/skm/pkg/jobs"
	"github.com/alswl/skm/skm/pkg/services"
	"github.com/alswl/skm/skm/pkg/tui/components"
	pages "github.com/alswl/skm/skm/pkg/tui/widgets"
)

// Run starts the TUI. It must only be called when the tool was launched with
// no known subcommand (FR-001). The UI never writes files directly; all
// mutations go through the shared services layer. A cancelled context stops
// the program (go-tui-guides.md: tea.WithContext).
func Run(ctx context.Context, svc *services.Services) error {
	return RunLocalized(ctx, svc, i18n.Translator{})
}

// RunLocalized starts the UI with an immutable startup language.
func RunLocalized(ctx context.Context, svc *services.Services, tr i18n.Translator) error {
	if !isTerminal() {
		return fmt.Errorf("tui: requires an interactive terminal; use a subcommand (e.g. skm list --json) for scriptable output")
	}
	m := initialModel(ctx, svc)
	m.translation = tr
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithContext(ctx))
	if _, err := p.Run(); err != nil {
		return fmt.Errorf("tui: %w", err)
	}
	return nil
}

// isTerminal reports whether both stdin and stdout are character devices, i.e.
// the program is not piped or running under CI (go-tui-guides.md: degrade
// gracefully when not a TTY).
func isTerminal() bool {
	return isTerminalFile(os.Stdin) && isTerminalFile(os.Stdout)
}

// isTerminalFile reports whether f is an interactive terminal (ioctl check;
// ModeCharDevice alone would accept /dev/null).
func isTerminalFile(f *os.File) bool {
	return isatty.IsTerminal(f.Fd())
}

// model is the top-level Bubble Tea model: a paged list on the left and a
// detail pane on the right (tui-contract.md).
type model struct {
	translation      i18n.Translator
	ctx              context.Context
	svc              *services.Services
	queue            *jobs.Queue
	directoryTags    map[string][]string
	directoryTagsErr error
	entries          []*common.Entry // full scan result
	filtered         []*common.Entry // after search filter, sorted by source
	rows             []dispRow       // display rows: section headers interleaved with entries
	entryRow         []int           // entryRow[i] = index into rows for filtered[i]
	// filteredHaveGroups is whether any currently-visible entry carries a
	// group, cached alongside filtered because showGroupColumn asks it up to
	// four times per frame from View (header row, entry rows, and twice more
	// via showInstallColumns) and answering it means walking every filtered
	// entry — the same reason install state is derived in Update, not View.
	filteredHaveGroups bool
	cursor             int // index into filtered (selectable entries only)
	page               int // 0-based page over display rows
	pageSize           int
	search             string
	searching          bool
	showArchived       bool // archived entries are hidden until toggled with `.`
	importing          bool
	importAddr         string
	importCursor       int // rune offset in importAddr
	importInput        textinput.Model
	status             string    // last action status line
	statusSetAt        time.Time // when status was last set to a non-empty value; drives statusAutoHide
	width              int
	height             int

	keys     components.KeyMap
	help     help.Model
	showHelp bool

	loading  bool // true while the initial scan is still running (spinner shown in place of the list)
	spinner  spinner.Model
	spinning bool // true while a spinner.Tick loop is in flight; keeps exactly one loop running

	showDetail                 bool   // true renders the full-screen detail page (Enter/v)
	detail                     string // detail page content, built lazily in openDetail
	detailOffset               int    // scroll offset (lines) into the detail content; j/k scroll it
	detailTargets              int    // number of kind-matching targets (cached in Update; View must stay pure)
	detailInstalled            bool   // whether the entry is installed in any matching target (cached in Update)
	detailMachineSequence      uint64
	detailMachineLoading       bool
	detailOpenLocationsPending bool
	detailMachineItems         []common.InstallationObservation
	detailMachineError         error

	// req-2 §1 modals and task center.
	picker       *pages.Picker        // active multi/single-select modal (nil when closed)
	confirm      *pages.Confirm       // active confirmation modal (nil when closed)
	showTasks    bool                 // task-center view (J)
	tasksCursor  int                  // cursor into the flattened task list
	installs     installStates        // the model-owned view of install health; see install_state.go
	forceRetries map[int64]forceRetry // job id -> force-retry offer, for jobs that failed needing --force

	// 002-open-provider-target US2: Target configuration editor.
	showTargets     bool          // target list/editor view (t)
	targetsCursor   int           // cursor into svc.Cfg.Targets
	targetWizard    *targetWizard // active add/edit text-entry step (nil when idle)
	machine         machineDirectoryState
	machinePending  tea.Cmd
	location        *installationLocationState
	locationRequest uint64
	tagViewRequest  uint64

	// Provider filter tabs (Tab/Shift+Tab): providerTabs[0] is always
	// tabAll; providerTabs[providerTabIdx] is the active filter.
	providerTabs   []string
	providerTabIdx int

	// pendingSelect is the repository-relative identity of an entry changed by
	// a successful import or single update. Imports reveal their new entry by
	// clearing only filters that hide it; other actions retain their filters.
	pendingSelect      string
	pendingReveal      bool
	pendingScanRequest uint64
	catalogScanRequest uint64
	catalogScanApplied uint64

	// providerIcons maps a provider id (entry.ProviderID) to its declared
	// one-glyph icon, computed once at startup (the registry never changes
	// after Services.New()). Precomputed here rather than looked up in View,
	// since a plugin provider's Capability() makes a subprocess call and View
	// must stay pure/fast.
	providerIcons map[string]string
}

// tabAll and tabNone are the two synthetic provider-tab values: tabAll shows
// every entry (no filter); tabNone groups entries with no mode_id. Real
// provider mode_id values are never empty, so tabAll's "" never collides
// with a real tab.
const (
	tabAll  = ""
	tabNone = "none"
)

const unresolvedProviderLabel = "unresolved"

func providerDisplayID(id string) string {
	if id == "" || id == "unknown" {
		return tabNone
	}
	return id
}

func providerDisplayLabel(id string) string {
	if providerDisplayID(id) == tabNone {
		return unresolvedProviderLabel
	}
	return id
}

// initialModel returns a pointer model: the TUI runs on a single heap-allocated
// *model so every closure capturing the receiver (picker/confirm callbacks,
// job runners) always refers to the live model object. A value-based model
// would copy the receiver each Update and closures would mutate stale copies —
// the modals they open (confirm after a picker, next picker, status lines)
// would silently never appear in the running program.
func initialModel(ctx context.Context, svc *services.Services) *model {
	m := &model{
		ctx:           ctx,
		svc:           svc,
		queue:         jobs.New(32),
		pageSize:      20,
		keys:          components.DefaultKeys(),
		help:          help.New(),
		loading:       true,
		spinner:       spinner.New(),
		providerIcons: svc.ProviderIcons(),
	}
	return m
}

// unknownProviderIcon marks an entry whose ProviderID (including "", i.e. none
// recorded) has no registered/loaded provider declaring an icon — e.g. the
// "self-build" bucket (providers.NewSelfBuild) covers ProviderID
// "self-build"; a truly empty or unrecognized ProviderID falls back here.
const unknownProviderIcon = "❓"

// providerIcon returns the icon declared by the provider that imported an
// entry (its ProviderID), or unknownProviderIcon when the ProviderID doesn't resolve
// to a provider that declared one — a pure map lookup, safe to call from
// View.
func (m model) providerIcon(modeID string) string {
	if icon, ok := m.providerIcons[modeID]; ok {
		return icon
	}
	return unknownProviderIcon
}

// statusAutoHide is how long a one-off status-line notification (e.g.
// "archived shown", a rejection reason, a job result) stays visible before
// clearing itself, so it never sits stale forever if the user doesn't happen
// to press a key afterward (handleKey already clears it on the next
// keypress; this covers the case where there isn't one).
const statusAutoHide = 3 * time.Second

// setStatus is the single place that sets the transient status-line message
// (every "m.status = …" assignment in the package goes through this): it
// records when the message was set so the recurring statusTick can auto-hide
// it after statusAutoHide.
func (m *model) setStatus(s string) {
	m.status = m.translation.Text(s)
	m.statusSetAt = time.Now()
}

// statusTickMsg drives the periodic check that auto-hides a stale status
// message (statusAutoHide). It ticks for the whole program lifetime, like
// waitForResult's listener loop — status can be set from far outside any key
// handler (a background job's result, jobs_wire.go), so a self-perpetuating
// tick is simpler and more robust than trying to arm/disarm a one-shot timer
// from every call site that can set or clear m.status.
type statusTickMsg struct{}

// statusTickInterval is how often statusTickMsg fires — frequent enough that
// the 3s auto-hide feels prompt, infrequent enough to be free.
const statusTickInterval = 250 * time.Millisecond

func statusTickCmd() tea.Cmd {
	return tea.Tick(statusTickInterval, func(time.Time) tea.Msg { return statusTickMsg{} })
}

// scanReason says what occasioned a scan. The scan itself is identical in all
// three cases; only what applying the result does *besides* installing the
// entries differs (clear the loading spinner / report a count), so this is a
// field rather than three parallel message types and commands.
type scanReason int

const (
	scanInitial  scanReason = iota // startup, behind the loading spinner
	scanAfterJob                   // a background job finished and may have changed things
	scanManual                     // the user pressed R and is owed an answer
)

// scanDoneMsg carries a completed background scan and the install states
// derived from it.
type scanDoneMsg struct {
	reason           scanReason
	request          uint64
	entries          []*common.Entry
	cols             installStates
	directoryTags    map[string][]string
	directoryTagsErr error
}

func (m *model) scanCmd(reason scanReason) tea.Cmd {
	m.catalogScanRequest++
	return scanCatalog(m.svc, reason, m.catalogScanRequest)
}

// scanCatalog runs the potentially slow filesystem scan off the Bubble Tea event
// loop, so the program renders immediately instead of blocking before the
// first frame (startup), and stays responsive to the task center, cancel and
// navigation while a rescan runs (after a job, or on R). It derives the
// install states here too, for the same reason and because they are the far
// more expensive half.
func scanCatalog(svc *services.Services, reason scanReason, request uint64) tea.Cmd {
	return func() tea.Msg {
		entries := svc.Scan()
		tags, err := svc.CatalogDirectoryTags()
		return scanDoneMsg{reason: reason, request: request, entries: entries, cols: scanInstallStates(svc, entries), directoryTags: tags, directoryTagsErr: err}
	}
}

// computeProviderTabs derives the provider filter tabs from the current scan:
// tabAll, then every distinct mode_id in sorted order, then tabNone if any
// entry has no mode_id. Called after every scan (startup and job completion),
// like scanInstallStates — but from applyEntries, since it is pure in-memory work
// and cheap enough for the event loop.
func (m *model) Init() tea.Cmd {
	if m.loading {
		// Startup owns request zero. Subsequent requests are numbered in Update.
		return tea.Batch(m.spinnerCmd(), scanCatalog(m.svc, scanInitial, 0), waitForResult(m.queue), statusTickCmd())
	}
	return waitForResult(m.queue)
}

// Update wraps the per-message handling so every returned command carries the
// spinner tick along when one is needed. Jobs are submitted from many places
// (key handlers, picker and confirm callbacks), so restarting the animation
// here — rather than at each submission site — is what makes the status bar
// spin for every background task, not just the startup scan.
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	model, cmd := m.update(msg)
	pending := m.machinePending
	m.machinePending = nil
	return model, tea.Batch(cmd, pending, m.spinnerCmd())
}

// spinnerActive reports whether anything the user is waiting on is in flight.
// The queue is nil in tests that drive the model without a background worker.
func (m model) spinnerActive() bool {
	return m.loading || (m.queue != nil && m.queue.Busy())
}

// spinnerCmd starts the tick loop when work is in flight and no loop is
// already running, so the frames never double up (two loops would advance the
// spinner twice per tick and flicker).
func (m *model) spinnerCmd() tea.Cmd {
	if m.spinning || !m.spinnerActive() {
		return nil
	}
	m.spinning = true
	return m.spinner.Tick
}

func (m *model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.help.Width = maxInt(1, msg.Width-4) // frame inner width
		m.pageSize = maxInt(1, m.height-8)    // list area: top, tabbar, install-header, [list], sep, status, sep, help, bottom (must match listView's rows)
		if m.importing {
			m.resizeImportInput()
		}
		m.refreshFiltered()
		return m, nil
	case tea.KeyMsg:
		cmd := m.handleKey(msg)
		return m, cmd
	case machineDirectoriesMsg:
		return m, m.acceptMachineDirectories(msg)
	case machineScanMsg:
		m.acceptMachineScan(msg)
		return m, nil
	case machineSkillScanMsg:
		m.acceptMachineSkillScan(msg)
		return m, nil
	case tagCatalogMsg:
		m.acceptTagCatalog(msg)
		return m, nil
	case tagMutationMsg:
		m.acceptTagMutation(msg)
		return m, nil
	case tagMutationDoneMsg:
		return m, m.acceptTagMutationDone(msg)
	case locationCoverageMsg:
		m.acceptLocationCoverage(msg)
		return m, nil
	case locationPreviewMsg:
		m.acceptLocationPreview(msg)
		return m, nil
	case locationAppliedMsg:
		return m, m.acceptLocationApplied(msg)
	case machineCapturePlanMsg:
		m.acceptMachineCapturePlan(msg)
		return m, nil
	case machineCaptureDoneMsg:
		return m, m.acceptMachineCaptureDone(msg)
	case machineTagDoneMsg:
		return m, m.acceptMachineTagDone(msg)
	case machineInstallPlanMsg:
		m.acceptMachineInstallPlan(msg)
		return m, nil
	case machineInstallDoneMsg:
		return m, m.acceptMachineInstallDone(msg)
	case machineUnlinkPlanMsg:
		m.acceptMachineUnlinkPlan(msg)
		return m, nil
	case machineUnlinkDoneMsg:
		return m, m.acceptMachineUnlinkDone(msg)
	case machineDiscoverMsg:
		m.acceptMachineDiscover(msg)
		return m, nil
	case machinePathDoneMsg:
		return m, m.acceptMachinePathDone(msg)
	case machineRegisterDoneMsg:
		return m, m.acceptMachineRegisterDone(msg)
	case machineDeclarationsMsg:
		m.acceptMachineDeclarations(msg)
		return m, nil
	case machineDropPlanMsg:
		m.acceptMachineDropPlan(msg)
		return m, nil
	case machineDropDoneMsg:
		return m, m.acceptMachineDropDone(msg)
	case machineRestorePlanMsg:
		m.acceptMachineRestorePlan(msg)
		return m, nil
	case machineRestoreDoneMsg:
		return m, m.acceptMachineRestoreDone(msg)
	case jobDoneMsg:
		// handleJobDone only returns the follow-up rescan (or nil); this is
		// the one place that re-arms the queue's result listener, so each job
		// completion keeps exactly one listener alive (see
		// TestScanDoneMsgDoesNotDoubleArmResultListener).
		return m, tea.Batch(m.handleJobDone(msg.Result), waitForResult(m.queue))
	case scanDoneMsg:
		if msg.reason == scanInitial {
			m.loading = false
		}
		// Once an import succeeds, only its rescan or a later request can
		// update the catalog and replace the import status.
		if msg.request < m.catalogScanApplied || (m.pendingReveal && msg.request < m.pendingScanRequest) {
			return m, nil
		}
		m.catalogScanApplied = msg.request
		m.directoryTags, m.directoryTagsErr = msg.directoryTags, msg.directoryTagsErr
		m.applyEntriesForScan(msg.entries, msg.cols, msg.request)
		if m.showDetail && m.cursor < len(m.filtered) {
			m.refreshDetail() // the entry may have moved/installed; show the new state
		}
		if msg.reason == scanManual {
			m.setStatus(m.translation.Format("refreshed: %d entries", len(msg.entries)))
		}
		// No listener is armed here: Init started the one persistent
		// job-result listener, and jobDoneMsg re-arms it (see
		// TestScanDoneMsgDoesNotDoubleArmResultListener).
		return m, nil
	case statusTickMsg:
		if m.status != "" && time.Since(m.statusSetAt) >= statusAutoHide {
			m.status = ""
		}
		return m, statusTickCmd()
	case spinner.TickMsg:
		if !m.spinnerActive() {
			// Nothing left to wait on: end the loop so the spinner stops
			// animating until the next scan or job restarts it.
			m.spinning = false
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	default:
		return m, nil
	}
}

// handleKey dispatches a keypress to the active mode's handler. It first
// drops any stale one-off notification (e.g. "archived shown", a rejection
// reason) left over from a previous keypress: earlier this was only cleared
// on list-view cursor movement, so any other next action (opening detail,
// switching tabs, opening a picker, …) left it stuck in the status bar
// indefinitely instead of reverting to the current selection summary.
func (m *model) handleKey(msg tea.KeyMsg) tea.Cmd {
	m.status = ""
	if m.searching {
		return m.handleSearchKey(msg)
	}
	if m.importing {
		return m.handleImportKey(msg)
	}
	if m.picker != nil {
		return m.handlePickerKey(msg)
	}
	if m.confirm != nil {
		return m.handleConfirmKey(msg)
	}
	if m.showTasks {
		return m.handleTasksKey(msg)
	}
	if m.targetWizard != nil {
		return m.handleTargetWizardKey(msg)
	}
	if m.showTargets {
		return m.handleTargetsKey(msg)
	}
	if m.machine.open {
		return m.handleMachineKey(msg)
	}
	if m.showDetail {
		return m.handleDetailKey(msg)
	}
	return m.handleListKey(msg)
}

// openDetail builds and shows the full-screen detail page for the selected
// entry (Enter/v, tui-contract.md). The filesystem reads happen here, in
// Update, so View stays pure.
func (m *model) clearSearch() {
	if m.search != "" {
		m.search = ""
		m.refreshFiltered()
	}
}

// installSelected starts installation for the highlighted entry.
func (m *model) installSelected() {
	if m.cursor >= len(m.filtered) {
		return
	}
	entry := m.filtered[m.cursor]
	if entry.Status != common.StatusActive {
		m.setStatus(m.translation.Format("%s is %s; only active entries can be installed", entry.Name, m.translation.Text(string(entry.Status))))
		return
	}
	if entry.Kind == common.KindSkill {
		m.planSelectedSkill()
		return
	}
	m.openInstallsPicker(entry)
}

// openInstallsPicker presents the entry's kind-matching targets. Each checkbox
// expresses the desired installation state, initialized from the real state.
func (m *model) openInstallsPicker(entry *common.Entry) {
	cells := m.installs.forEntry(entry.Path)
	if len(cells) == 0 {
		m.setStatus(m.translation.Format("%s: no targets accept a %s", entry.Name, m.translation.Text(string(entry.Kind))))
		return
	}
	items := make([]pages.PickerItem, len(cells))
	for i, c := range cells {
		// Mark repairable states so a conflict/dangling row does not read as a
		// plain absent one: checking it installs (force) over the blockage,
		// unchecking a conflict removes the foreign object (see below).
		label := fmt.Sprintf("%s (%s)", c.name, m.translation.Text(string(c.state)))
		if c.state == common.InstallConflict || c.state == common.InstallDangling {
			label = "⚠ " + label
		}
		items[i] = pages.PickerItem{
			Label:         label,
			Value:         c.name,
			Checked:       c.state == common.InstallInstalled,
			Indeterminate: c.state == common.InstallConflict || c.state == common.InstallDangling,
		}
	}
	name := entry.Name
	ref := m.svc.Repo.RelPath(entry.Path)
	m.picker = &pages.Picker{
		Title: m.translation.Text("User Installs · ") + name,
		Hint:  "[space] cycle state  [enter] apply  [esc/q] cancel",
		Items: items,
		OnConfirm: func(sel []pages.PickerItem) {
			desired := make(map[string]bool, len(sel))
			unchanged := make(map[string]bool, len(sel))
			for _, it := range sel {
				if it.Indeterminate {
					unchanged[it.Value] = true
				} else {
					desired[it.Value] = true
				}
			}
			// cells is the state the picker was drawn from, so what gets applied
			// is exactly what the user was shown — and, like everywhere else,
			// costs no probe on the event loop.
			var installTargets, uninstallTargets, removeTargets []string
			for _, c := range cells {
				if unchanged[c.name] {
					continue
				}
				if desired[c.name] && c.state != common.InstallInstalled {
					installTargets = append(installTargets, c.name)
				}
				if !desired[c.name] {
					switch c.state {
					case common.InstallInstalled, common.InstallDangling:
						uninstallTargets = append(uninstallTargets, c.name)
					case common.InstallConflict:
						// Unchecking a conflict means "leave this target absent":
						// remove the foreign object blocking it, the inverse of
						// the force-install the F key offers.
						removeTargets = append(removeTargets, c.name)
					}
				}
			}
			m.applyInstallChanges(ref, name, installTargets, uninstallTargets, removeTargets)
		},
	}
}

func (m *model) applyInstallChanges(ref, name string, installTargets, uninstallTargets, removeTargets []string) {
	if len(installTargets) == 0 && len(uninstallTargets) == 0 && len(removeTargets) == 0 {
		m.setStatus(m.translation.Format("installs: no changes for %s", name))
		return
	}
	if len(uninstallTargets) == 0 && len(removeTargets) == 0 {
		m.runInstallChanges(ref, name, installTargets, nil, nil)
		return
	}
	prompt := m.translation.Format("Apply install changes for %s?", name)
	if len(installTargets) > 0 {
		prompt += m.translation.Text("\nInstall: ") + strings.Join(installTargets, ", ")
	}
	if len(uninstallTargets) > 0 {
		prompt += m.translation.Text("\nRemove: ") + strings.Join(uninstallTargets, ", ")
	}
	if len(removeTargets) > 0 {
		prompt += m.translation.Text("\nRemove foreign object: ") + strings.Join(removeTargets, ", ")
	}
	m.confirm = &pages.Confirm{Prompt: prompt, OnYes: func() {
		m.runInstallChanges(ref, name, installTargets, uninstallTargets, removeTargets)
	}}
}

// runInstallChanges reconciles the selected targets with their requested
// install state. Removals run first; uninstalls only ever remove managed
// installs, while a conflict's foreign object is removed explicitly
// (removeTargets), restoring that target to absent.
func (m *model) runInstallChanges(ref, name string, installTargets, uninstallTargets, removeTargets []string) {
	attempt := func(force bool) func(ctx context.Context) (any, error) {
		return func(ctx context.Context) (any, error) {
			var messages []string
			if len(uninstallTargets) > 0 {
				result, err := m.svc.Uninstall(ctx, ref, services.InstallOptions{Targets: uninstallTargets})
				if err != nil {
					return nil, err
				}
				messages = append(messages, localizedInstallStatusMessage("uninstall", name, result, m.translation))
			}
			if len(removeTargets) > 0 {
				result, err := m.svc.RemoveForeign(ctx, ref, removeTargets)
				if err != nil {
					return nil, err
				}
				removed := 0
				for _, r := range result.Results {
					if r.Changed {
						removed++
					}
				}
				messages = append(messages, m.translation.Format("removed %d foreign object(s) for %s", removed, name))
			}
			if len(installTargets) > 0 {
				result, err := m.svc.Install(ctx, ref, services.InstallOptions{Targets: installTargets, Force: force})
				if err != nil {
					return nil, err
				}
				messages = append(messages, localizedInstallStatusMessage("install", name, result, m.translation))
			}
			return strings.Join(messages, "; "), nil
		}
	}
	if len(installTargets) > 0 {
		m.submitJobForce(m.translation.Text("installs ")+name, attempt(false), attempt(true))
		return
	}
	m.submitJob(m.translation.Text("installs ")+name, attempt(false))
}

// runInstall submits an install/uninstall job scoped to the chosen targets.
// An install that hits a same-named non-managed object at the destination
// fails with a needs-force error (Installer.Install); submitJobForce turns
// that into a confirm-then-retry offer instead of a dead end. Uninstall never
// needs force (it only ever removes a managed install, never a real file), so
// it runs as a plain job.
func (m *model) runInstall(action, name string, targets []string) {
	attempt := func(force bool) func(ctx context.Context) (any, error) {
		return func(ctx context.Context) (any, error) {
			opts := services.InstallOptions{Targets: targets, Force: force}
			var result *services.InstallResult
			var err error
			if action == "install" {
				result, err = m.svc.Install(ctx, name, opts)
			} else {
				result, err = m.svc.Uninstall(ctx, name, opts)
			}
			if err != nil {
				return nil, err
			}
			return localizedInstallStatusMessage(action, name, result, m.translation), nil
		}
	}
	if action == "install" {
		m.submitJobForce(action+" "+name, attempt(false), attempt(true))
		return
	}
	m.submitJob(action+" "+name, attempt(false))
}

func installStatusMessage(action, name string, result *services.InstallResult) string {
	return localizedInstallStatusMessage(action, name, result, i18n.Translator{})
}

func localizedInstallStatusMessage(action, name string, result *services.InstallResult, tr i18n.Translator) string {
	changed := 0
	for _, report := range result.Results {
		if report.Changed {
			changed++
		}
	}
	unchanged := len(result.Results) - changed
	if changed == 0 {
		return tr.Format("%s %s: no managed installs changed", tr.Text(action), name)
	}
	message := tr.Format("%sed %s across %d target(s)", tr.Text(action), name, changed)
	if unchanged > 0 {
		message += tr.Format("; %d unchanged", unchanged)
	}
	return message
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// clampInt bounds v to [lo, hi].
func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
