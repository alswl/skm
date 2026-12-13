package services

import (
	"context"

	"github.com/alswl/skm/skm/pkg/common"
	"github.com/alswl/skm/skm/pkg/dal"
)

// InstallOptions controls an install/uninstall action.
type InstallOptions struct {
	// Targets names or platforms to act on; empty means all kind-matching targets.
	Targets []string
	Force   bool
	DryRun  bool
}

// InstallResult is the CLI JSON report for install/uninstall
// (contract/cli-json.md).
type InstallResult struct {
	Action  string                 `json:"action"`
	Name    string                 `json:"name"`
	DryRun  bool                   `json:"dry_run"`
	Results []common.InstallReport `json:"results"`
	Success bool                   `json:"success"`
}

// Install installs entry into the selected targets (FR-014..FR-018).
func (s *Services) Install(ctx context.Context, name string, opts InstallOptions) (*InstallResult, error) {
	return s.runInstall(ctx, "install", name, opts)
}

// Uninstall removes only managed installs of entry (FR-017).
func (s *Services) Uninstall(ctx context.Context, name string, opts InstallOptions) (*InstallResult, error) {
	return s.runInstall(ctx, "uninstall", name, opts)
}

func (s *Services) runInstall(ctx context.Context, action, name string, opts InstallOptions) (*InstallResult, error) {
	entry, err := s.ResolveEntry(name)
	if err != nil {
		return nil, common.Diagnosticf("install.generic", "%s: %w", action, err)
	}
	if entry == nil {
		return nil, common.WithExitCode(common.Diagnosticf("install.not_found", "%s: entry %q not found", action, name), common.ExitObject)
	}
	if entry.Status != common.StatusActive {
		return nil, common.WithExitCode(common.Diagnosticf("install.inactive", "%s: entry %q is %s; only active entries can be %sed", action, name, entry.Status, action), common.ExitObject)
	}
	targets, err := s.selectTargets(entry, opts.Targets)
	if err != nil {
		return nil, err
	}
	result := &InstallResult{Action: action, Name: name, DryRun: opts.DryRun, Results: []common.InstallReport{}}

	if opts.DryRun {
		for _, t := range targets {
			report := common.InstallReport{Target: t.Name, Status: s.Installer.State(entry, t)}
			report.Changed = report.Status != desiredInstallState(action)
			report.Status = desiredInstallState(action)
			result.Results = append(result.Results, report)
		}
		result.Success = true
		return result, nil
	}

	lock, err := dal.AcquireLock(ctx, s.Cfg.Root)
	if err != nil {
		return nil, common.WithExitCode(err, common.ExitError)
	}
	defer lock.Release()

	tx := &dal.FileTransaction{}
	for _, t := range targets {
		var changed bool
		var err error
		if action == "install" {
			changed, err = s.Installer.Install(tx, entry, t, opts.Force)
		} else {
			changed, err = s.Installer.Uninstall(tx, entry, t)
		}
		if err != nil {
			_ = tx.Rollback()
			return nil, err
		}
		result.Results = append(result.Results, common.InstallReport{
			Target:  t.Name,
			Status:  desiredInstallState(action),
			Changed: changed,
		})
	}
	tx.Commit()
	result.Success = true
	return result, nil
}

// RemoveForeign removes the foreign objects blocking entry's installs in the
// named targets (the installs picker's "uninstall a conflict" path). Callers
// confirm the removal first — unlike Uninstall it deletes the occupying object.
func (s *Services) RemoveForeign(ctx context.Context, name string, targets []string) (*InstallResult, error) {
	entry, err := s.ResolveEntry(name)
	if err != nil {
		return nil, common.Diagnosticf("install.foreign_error", "remove-foreign: %w", err)
	}
	if entry == nil {
		return nil, common.WithExitCode(common.Diagnosticf("install.foreign_missing", "remove-foreign: entry %q not found", name), common.ExitObject)
	}
	if entry.Status != common.StatusActive {
		return nil, common.WithExitCode(common.Diagnosticf("install.foreign_inactive", "remove-foreign: entry %q is %s; only active entries can be managed", name, entry.Status), common.ExitObject)
	}
	sel, err := s.selectTargets(entry, targets)
	if err != nil {
		return nil, err
	}
	lock, err := dal.AcquireLock(ctx, s.Cfg.Root)
	if err != nil {
		return nil, common.WithExitCode(err, common.ExitError)
	}
	defer lock.Release()

	tx := &dal.FileTransaction{}
	result := &InstallResult{Action: "remove-foreign", Name: name, Results: []common.InstallReport{}}
	for _, t := range sel {
		changed, err := s.Installer.RemoveForeign(tx, entry, t)
		if err != nil {
			_ = tx.Rollback()
			return nil, err
		}
		result.Results = append(result.Results, common.InstallReport{Target: t.Name, Status: common.InstallAbsent, Changed: changed})
	}
	tx.Commit()
	result.Success = true
	return result, nil
}

// Invalid explicit selections are argument errors (exit 2 per exit-codes.md).
func (s *Services) selectTargets(entry *common.Entry, names []string) ([]common.InstallTarget, error) {
	if len(names) == 0 {
		return s.Installer.Targets(entry), nil
	}
	targets, err := s.resolveTargets(entry.Kind, names)
	if err != nil {
		return nil, common.WithExitCode(err, common.ExitError)
	}
	for _, t := range targets {
		if !s.Installer.Matches(entry, t) {
			return nil, common.WithExitCode(common.Diagnosticf("install.incompatible", "target %q does not accept a %s entry", t.Name, entry.Kind), common.ExitError)
		}
	}
	return targets, nil
}

func desiredInstallState(action string) common.InstallState {
	if action == "install" {
		return common.InstallInstalled
	}
	return common.InstallAbsent
}
