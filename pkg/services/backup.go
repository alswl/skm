package services

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/alswl/skm/skm/pkg/common"
	"github.com/alswl/skm/skm/pkg/dal"
)

// BackupCreateResult is the CLI/TUI-facing result of `backup create`.
type BackupCreateResult struct {
	Path    string   `json:"path"`
	Entries []string `json:"entries"`
}

type BackupRestoreItemResult struct {
	Path       string                 `json:"path"`
	Status     string                 `json:"status"` // restored | failed
	Reason     string                 `json:"reason,omitempty"`
	Diagnostic error                  `json:"-"`
	Results    []common.InstallReport `json:"results,omitempty"`
}

type BackupRestoreResult struct {
	Path    string                    `json:"path"`
	Items   []BackupRestoreItemResult `json:"items"`
	Success bool                      `json:"success"`
}

const backupFileSuffix = ".json"

// backupEntryInstall records which currently-installed targets one entry root
// was on at backup time, so restore can put it back on the same targets.
type backupEntryInstall struct {
	Root    string   `json:"root"`
	Targets []string `json:"targets"`
}

// backupDocument is the whole snapshot: a single minified JSON document
// recording which entries existed and where they were installed. It never
// carries entry file content — the repository (typically git) is the sole
// source of truth for that; restoring content is that system's job, not
// backup's.
type backupDocument struct {
	CreatedAt time.Time            `json:"created_at"`
	Entries   []string             `json:"entries"`
	Roots     []string             `json:"roots"`
	Installs  []backupEntryInstall `json:"installs,omitempty"`
}

func (s *Services) backupsDir() string {
	return filepath.Join(s.Cfg.ConfigDir, "backups")
}

// defaultBackupPath names a new backup after the moment it was taken; the
// caller may pass any path instead.
func (s *Services) defaultBackupPath() string {
	return filepath.Join(s.backupsDir(), time.Now().UTC().Format("20060102T150405Z")+backupFileSuffix)
}

// CreateBackup never produces or consumes a share payload; backup and share
// are deliberately separate local vs. cross-user mechanisms (research.md #5).
func (s *Services) CreateBackup(_ context.Context, dest string) (*BackupCreateResult, error) {
	if dest == "" {
		dest = s.defaultBackupPath()
	}
	doc := backupDocument{CreatedAt: time.Now().UTC()}

	for _, top := range []string{"skills", "commands"} {
		src := filepath.Join(s.Cfg.Root, top)
		if !dal.PathExists(src) {
			continue
		}
		roots, err := collectBackupRoots(s.Cfg.Root, src)
		if err != nil {
			return nil, common.WithExitCode(common.Diagnosticf("backup.generic", "backup: %w", err), common.ExitError)
		}
		doc.Roots = append(doc.Roots, roots...)
		doc.Entries = append(doc.Entries, top)
	}
	if len(doc.Entries) == 0 {
		return nil, common.WithExitCode(common.Diagnosticf("backup.empty_repo", "backup: no local repository content to back up"), common.ExitObject)
	}
	sort.Strings(doc.Roots)
	for _, root := range doc.Roots {
		entry, err := s.ResolveEntry(root)
		if err != nil || entry == nil {
			continue
		}
		var targets []string
		for _, t := range s.Installer.Targets(entry) {
			if s.Installer.State(entry, t) == common.InstallInstalled {
				targets = append(targets, t.Name)
			}
		}
		if len(targets) > 0 {
			doc.Installs = append(doc.Installs, backupEntryInstall{Root: root, Targets: targets})
		}
	}

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return nil, common.WithExitCode(common.Diagnosticf("backup.generic", "backup: %w", err), common.ExitError)
	}
	if err := writeBackupDocument(dest, doc); err != nil {
		return nil, common.WithExitCode(common.Diagnosticf("backup.generic", "backup: %w", err), common.ExitError)
	}
	return &BackupCreateResult{Path: dest, Entries: doc.Entries}, nil
}

// RestoreBackup reinstalls every backed-up entry that still exists in the
// repository to whichever of its previously-installed targets still exist
// and still accept it. It never recreates an entry's content — backup
// carries no file bytes — so an entry that no longer exists is reported as
// failed rather than restored. force authorizes reinstalling over whatever
// occupies a target path now.
func (s *Services) RestoreBackup(ctx context.Context, src string, force bool) (*BackupRestoreResult, error) {
	if src == "" {
		latest, err := s.latestBackupPath()
		if err != nil {
			return nil, err
		}
		src = latest
	}
	if !dal.PathExists(src) {
		return nil, common.WithExitCode(common.Diagnosticf("backup.missing", "backup: %q not found", src), common.ExitObject)
	}
	doc, err := readBackupDocument(src)
	if err != nil {
		return nil, common.WithExitCode(common.Diagnosticf("backup.generic", "backup: %w", err), common.ExitError)
	}
	if len(doc.Roots) == 0 {
		return nil, common.WithExitCode(common.Diagnosticf("backup.empty", "backup: %q contains no entries", src), common.ExitObject)
	}

	result := &BackupRestoreResult{Path: src, Items: make([]BackupRestoreItemResult, 0, len(doc.Roots)), Success: true}
	for _, root := range doc.Roots {
		item := BackupRestoreItemResult{Path: root}
		entry, err := s.ResolveEntry(root)
		if err != nil || entry == nil {
			item.Status = "failed"
			item.Diagnostic = common.Diagnosticf("backup.entry_missing", "entry no longer exists in the repository; backup carries no file content to recreate it")
			item.Reason = item.Diagnostic.Error()
			result.Success = false
			result.Items = append(result.Items, item)
			continue
		}
		item.Status = "restored"
		item.Results, item.Diagnostic = s.reinstallBackupEntry(ctx, root, installTargetsFor(doc.Installs, root), force)
		if item.Diagnostic != nil {
			item.Reason = item.Diagnostic.Error()
		}
		result.Items = append(result.Items, item)
	}
	return result, nil
}

// latestBackupPath picks the most recently written backup in the default
// directory. It sorts by modification time rather than by name, because a
// backup written to a caller-chosen path need not be named after its time.
func (s *Services) latestBackupPath() (string, error) {
	entries, err := os.ReadDir(s.backupsDir())
	if err != nil {
		return "", common.WithExitCode(common.Diagnosticf("backup.no_backups", "backup: no backups found"), common.ExitObject)
	}
	var newest string
	var newestAt time.Time
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), backupFileSuffix) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if newest == "" || info.ModTime().After(newestAt) {
			newest, newestAt = filepath.Join(s.backupsDir(), e.Name()), info.ModTime()
		}
	}
	if newest == "" {
		return "", common.WithExitCode(common.Diagnosticf("backup.no_backups", "backup: no backups found"), common.ExitObject)
	}
	return newest, nil
}

// collectBackupRoots walks src (an absolute path under root) and returns the
// root-relative directory of every entry it finds (identified by its marker
// file), mirroring how the repository itself identifies an entry. It reads
// no file content — a backup records which entries exist, never their bytes.
func collectBackupRoots(root, src string) ([]string, error) {
	var roots []string
	walkErr := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || (d.Name() != "SKILL.md" && d.Name() != "command.md") {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		roots = append(roots, filepath.ToSlash(filepath.Dir(rel)))
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}
	return roots, nil
}

func installTargetsFor(installs []backupEntryInstall, root string) []string {
	for _, ins := range installs {
		if ins.Root == root {
			return ins.Targets
		}
	}
	return nil
}

// reinstallBackupEntry reinstalls a just-restored entry to whichever of its
// recorded targets still exist and still accept it. A target that was
// removed or reconfigured since the backup was taken is silently dropped
// rather than failing the whole reinstall.
func (s *Services) reinstallBackupEntry(ctx context.Context, root string, targets []string, force bool) ([]common.InstallReport, error) {
	if len(targets) == 0 {
		return nil, nil
	}
	entry, err := s.ResolveEntry(root)
	if err != nil || entry == nil {
		return nil, common.Diagnosticf("backup.entry_unresolved", "restored, but could not resolve the entry to reinstall it")
	}
	var valid []string
	for _, name := range targets {
		t, ok := s.Installer.TargetByName(name)
		if !ok || !s.Installer.Matches(entry, t) {
			continue
		}
		valid = append(valid, name)
	}
	if len(valid) == 0 {
		return nil, nil
	}
	installed, err := s.Install(ctx, root, InstallOptions{Targets: valid, Force: force})
	if err != nil {
		return nil, common.Diagnosticf("backup.reinstall", "restored; reinstalling to its prior targets failed: %w", err)
	}
	return installed.Results, nil
}

func writeBackupDocument(dest string, doc backupDocument) error {
	raw, err := json.Marshal(doc) // compact: no indentation
	if err != nil {
		return err
	}
	return os.WriteFile(dest, raw, 0o644)
}

func readBackupDocument(src string) (backupDocument, error) {
	raw, err := os.ReadFile(src)
	if err != nil {
		return backupDocument{}, err
	}
	var doc backupDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return backupDocument{}, err
	}
	return doc, nil
}
