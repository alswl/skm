package services

import (
	"path/filepath"
	"strings"

	"github.com/alswl/skm/skm/pkg/common"
	"github.com/alswl/skm/skm/pkg/config"
	"github.com/alswl/skm/skm/pkg/engines"
	"github.com/alswl/skm/skm/pkg/installer"
	"github.com/alswl/skm/skm/pkg/providers"
)

// Services is the single orchestration entry shared by the CLI and TUI. All
// write paths flow through it (no two business logics invariant).
type Services struct {
	Cfg                  *config.Config
	Logger               *common.Logger
	Repo                 *engines.Repository
	Registry             *providers.Registry
	Installer            *installer.Installer
	TargetPlugins        map[string]TargetPluginDriver
	TargetPluginFailures []PluginLoadFailure
}

// New wires a Services instance from resolved config. Built-in providers
// (Local, SelfBuild, GitHub, GitLab, Skills.sh) are registered first in a
// stable order (FR-035, FR-009), then subprocess plugins from the configured
// plugin dirs (US8). Target plugins are discovered the same way, so a target
// declaring a "plugin:<id>" strategy resolves against an already-loaded set.
func New(cfg *config.Config, logger *common.Logger) (*Services, error) {
	reg := providers.NewRegistry()
	builtins, err := providers.Builtins()
	if err != nil {
		return nil, err
	}
	for _, p := range builtins {
		if err := reg.Register(p); err != nil {
			return nil, err
		}
	}

	loadedTargetPlugins, targetPluginFailures := DiscoverTargetPlugins(cfg.PluginDirs, logger)
	targetPlugins := make(map[string]TargetPluginDriver, len(loadedTargetPlugins))
	for _, p := range loadedTargetPlugins {
		targetPlugins[p.ID()] = externalTargetDriver{p}
	}
	for _, f := range targetPluginFailures {
		logger.Warn("target plugin load failed (isolated)", "path", f.Path, "err", &f.Reason)
	}

	svc := &Services{
		Cfg:                  cfg,
		Logger:               logger,
		Repo:                 engines.NewRepository(cfg.Root),
		Registry:             reg,
		TargetPlugins:        targetPlugins,
		TargetPluginFailures: targetPluginFailures,
		Installer:            installer.NewInstaller(cfg.Targets, installerDrivers(targetPlugins)),
	}
	svc.loadPlugins()
	svc.logInvalidTargets()
	return svc, nil
}

// logInvalidTargets warns (stderr) about each config.yaml target entry that could
// not be interpreted, without blocking startup — the readable entries in
// Cfg.Targets still load (FR-016).
func (s *Services) logInvalidTargets() {
	for _, inv := range s.Cfg.InvalidTargets {
		if inv.Diagnostic != nil {
			s.Logger.Warn("invalid config target entry (isolated)", "reason", inv.Diagnostic)
		} else {
			s.Logger.Warn("invalid config target entry (isolated)", "reason", inv.Reason)
		}
	}
}

// loadPlugins registers subprocess plugins after the built-ins in a stable
// order, isolating failures and rejecting duplicate ids (FR-035). Load
// failures are retained on the registry so `provider list/validate` can
// report the specific reason (002-open-provider-target FR-006).
func (s *Services) loadPlugins() {
	loaded, failures := DiscoverPlugins(s.Cfg.PluginDirs, s.Logger)
	for _, p := range loaded {
		if err := s.Registry.Register(p); err != nil {
			s.Logger.Warn("plugin registration skipped", "id", p.ID(), "err", err)
		}
	}
	s.Registry.SetLoadFailures(failures)
}

// Scan returns the current entry list.
func (s *Services) Scan() []*common.Entry {
	return s.Repo.Scan()
}

// FindEntry returns the entry addressed by ref, or nil. It is retained for
// callers that only need a best-effort lookup; state-changing operations use
// ResolveEntry so an ambiguous bare name can never select an arbitrary entry.
func (s *Services) FindEntry(ref string) *common.Entry {
	entry, _ := s.ResolveEntry(ref)
	return entry
}

// ResolveEntry returns the entry addressed by ref. An entry's identity
// is its repository-relative path, so a path-like ref (contains a separator,
// or is absolute) is matched against paths first — "archived/local/demo"
// resolves to the archived copy of a same-named pair; a bare name falls back
// to the first non-empty precedence tier for ergonomics. Error entries carry
// a name and are findable.
func (s *Services) ResolveEntry(ref string) (*common.Entry, error) {
	if ref == "" {
		return nil, nil
	}
	want := filepath.Clean(ref)
	if filepath.IsAbs(want) {
		want = s.Repo.RelPath(want)
	}
	entries := s.Repo.Scan()
	if strings.ContainsAny(ref, `/\`) {
		for _, e := range entries {
			if s.Repo.RelPath(e.Path) == want || (e.UpstreamPath != "" && s.Repo.RelPath(e.UpstreamPath) == want) {
				return e, nil
			}
		}
		return nil, nil
	}
	for _, archived := range []bool{false, true} {
		var matches []*common.Entry
		for _, e := range entries {
			if e.Name == ref && (e.Status == common.StatusArchived) == archived {
				matches = append(matches, e)
			}
		}
		if len(matches) == 1 {
			return matches[0], nil
		}
		if len(matches) > 1 {
			paths := make([]string, len(matches))
			for i, e := range matches {
				paths[i] = s.Repo.RelPath(e.Path)
			}
			return nil, ambiguous(ref, paths)
		}
	}
	return nil, nil
}
