package config

import (
	"os"
	"path/filepath"

	"github.com/alswl/skm/skm/pkg/common"
	"gopkg.in/yaml.v3"
)

// InvalidTarget is a config.yaml target entry that could not be interpreted,
// reported individually rather than discarding the whole config
// (002-open-provider-target FR-016, research R6).
type InvalidTarget struct {
	Reason     string `json:"reason"`
	Diagnostic error  `json:"-"`
}

// ValidateTarget reports why t is invalid (target-config.md), or "" when
// valid: name/platform/path non-empty, name unique is checked by the caller,
// accepts is a non-empty subset of {skill,command}, and every accepted kind
// has a kind-compatible strategy.
func ValidateTarget(t common.InstallTarget) string {
	if err := TargetValidationError(t); err != nil {
		return err.Error()
	}
	return ""
}

// TargetValidationError supplies the diagnostic for human renderers.
func TargetValidationError(t common.InstallTarget) error {
	if t.Name == "" {
		return common.Diagnosticf("target.name_required", "name must be non-empty")
	}
	if t.Path == "" {
		return common.Diagnosticf("target.path_required", "path must be non-empty")
	}
	if len(t.Accepts) == 0 {
		return common.Diagnosticf("target.accepts_required", "accepts must be non-empty")
	}
	if t.NameRule != "" && !common.KnownNameRule(t.NameRule) {
		return common.Diagnosticf("target.name_rule_unknown", "unknown name_rule %q", t.NameRule)
	}
	for _, k := range t.Accepts {
		if k != common.KindSkill && k != common.KindCommand {
			return common.Diagnosticf("target.kind_unknown", "accepts contains unknown kind %q", k)
		}
		strategy, ok := t.Strategies[k]
		if !ok {
			return common.Diagnosticf("target.strategy_missing", "accepted kind %q has no declared strategy", k)
		}
		if !strategy.CompatibleWith(k) {
			return common.Diagnosticf("target.strategy_incompatible", "strategy %q is not compatible with kind %q", strategy, k)
		}
	}
	return nil
}

// AddTarget validates t, rejects a duplicate name (including a built-in's
// name — customize a built-in via UpdateTarget instead), and appends it to
// configDir's config.yaml.
func AddTarget(configDir string, t common.InstallTarget) (common.InstallTarget, error) {
	t = expandTarget(t)
	if reason := TargetValidationError(t); reason != nil {
		return common.InstallTarget{}, common.Diagnosticf("target.add_invalid", "target add: %s", reason)
	}
	for _, d := range DefaultTargets() {
		if d.Name == t.Name {
			return common.InstallTarget{}, common.Diagnosticf("target.add_builtin", "target add: %q already exists; use 'skm target update %q' to customize", t.Name, t.Name)
		}
	}
	targets, _ := loadTargetsRaw(configDir)
	for _, existing := range targets {
		if existing.Name == t.Name {
			return common.InstallTarget{}, common.Diagnosticf("target.add_existing", "target add: %q already exists", t.Name)
		}
	}
	targets = append(targets, t)
	if err := writeTargets(configDir, targets); err != nil {
		return common.InstallTarget{}, err
	}
	return t, nil
}

// UpdateTarget replaces the named target's fields and re-validates it. When
// name matches a built-in that has no user entry yet, a new user-owned
// override entry is seeded from the built-in and inserted into
// config.yaml, so future loads merge it in place of the built-in
// (mergeWithBuiltins).
func UpdateTarget(configDir, name string, apply func(*common.InstallTarget)) (common.InstallTarget, error) {
	targets, _ := loadTargetsRaw(configDir)
	for i, t := range targets {
		if t.Name != name {
			continue
		}
		apply(&t)
		t = expandTarget(t)
		if reason := TargetValidationError(t); reason != nil {
			return common.InstallTarget{}, common.Diagnosticf("target.update_invalid", "target update: %s", reason)
		}
		targets[i] = t
		if err := writeTargets(configDir, targets); err != nil {
			return common.InstallTarget{}, err
		}
		return t, nil
	}
	for _, d := range DefaultTargets() {
		if d.Name != name {
			continue
		}
		apply(&d)
		d = expandTarget(d)
		if reason := TargetValidationError(d); reason != nil {
			return common.InstallTarget{}, common.Diagnosticf("target.update_invalid", "target update: %s", reason)
		}
		targets = append(targets, d)
		if err := writeTargets(configDir, targets); err != nil {
			return common.InstallTarget{}, err
		}
		return d, nil
	}
	return common.InstallTarget{}, common.Diagnosticf("target.update_missing", "target update: %q not found", name)
}

// RemoveTarget deletes the named target. Assets already installed through it
// are left untouched (FR-018); removal only stops future installs. A
// built-in with no user override entry can't be removed — its name is
// always present via mergeWithBuiltins, so deleting it here would have no
// effect; the caller must customize it (UpdateTarget) first if they want it
// gone. A user's override entry for a built-in can be removed as usual: the
// built-in default reappears on the next load.
func RemoveTarget(configDir, name string) error {
	targets, _ := loadTargetsRaw(configDir)
	out := make([]common.InstallTarget, 0, len(targets))
	found := false
	for _, t := range targets {
		if t.Name == name {
			found = true
			continue
		}
		out = append(out, t)
	}
	if !found {
		for _, d := range DefaultTargets() {
			if d.Name == name {
				return common.Diagnosticf("target.remove_builtin", "cannot remove built-in target %q; use 'skm target update' to customize", name)
			}
		}
		return common.Diagnosticf("target.remove_missing", "target remove: %q not found", name)
	}
	return writeTargets(configDir, out)
}

// loadTargetsRaw reads config.yaml's targets without falling back to defaults,
// for the add/update/remove write path (an empty/missing field is an empty
// list).
func loadTargetsRaw(configDir string) ([]common.InstallTarget, []InvalidTarget) {
	set, err := loadSettings(configDir)
	if err != nil {
		return nil, nil
	}
	return normalizeTargets(set.Targets)
}

// writeTargets persists target additions and overrides in config.yaml.
func writeTargets(configDir string, targets []common.InstallTarget) error {
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return common.Diagnosticf("config.write", "write config.yaml: %w", err)
	}
	set, err := loadSettings(configDir)
	if err != nil {
		return err
	}
	set.Targets = targets
	data, err := yaml.Marshal(set)
	if err != nil {
		return common.Diagnosticf("config.write", "write config.yaml: %w", err)
	}
	if err := os.WriteFile(filepath.Join(configDir, SettingsFileName), data, 0o644); err != nil {
		return common.Diagnosticf("config.write", "write config.yaml: %w", err)
	}
	return nil
}

// PathState reports whether path is usable: writable (exists and a
// directory, or absent but its parent is writable), missing, or
// not_writable.
func PathState(path string) string {
	if fi, err := os.Stat(path); err == nil {
		if !fi.IsDir() {
			return "not_writable"
		}
		return "writable"
	}
	parent := filepath.Dir(path)
	if fi, err := os.Stat(parent); err == nil && fi.IsDir() {
		return "missing"
	}
	return "not_writable"
}
