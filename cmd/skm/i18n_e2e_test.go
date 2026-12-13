package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestE2EStartupLanguageAndMachineProtocols(t *testing.T) {
	base := t.TempDir()
	t.Setenv("HOME", filepath.Join(base, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "xdg"))
	t.Setenv("SKM_ROOT", "")
	t.Setenv("SKM_PLUGINS_DIR", "")
	t.Setenv("LC_ALL", "en_US.UTF-8")
	en, zh := filepath.Join(base, "en"), filepath.Join(base, "zh")
	writeTestFile(t, en, "config.yaml", "language: en\n")
	writeTestFile(t, zh, "config.yaml", "language: zh-CN\n")
	for _, tc := range []struct {
		name, help string
		args       []string
	}{
		{"separate", "用法：", []string{"list", "--config", zh, "--help"}},
		{"equals", "用法：", []string{"list", "--config=" + zh, "--help"}},
		{"last wins", "Usage:", []string{"list", "--config", zh, "--config=" + en, "--help"}},
		{"after delimiter", "Usage:", []string{"list", "--help", "--", "--config=" + zh}},
		{"value", "Usage:", []string{"list", "--root", "--config=" + zh, "--help"}},
		{"value separate", "Usage:", []string{"list", "--root", "--config", "--help"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, stderr, code := e2eRun(t, tc.args...)
			require.Zero(t, code, stderr)
			require.Contains(t, out, tc.help)
		})
	}
	_, stderr, code := e2eRun(t, "list", "--config", zh, "--fixture-invalid")
	require.Equal(t, 2, code)
	require.Contains(t, stderr, "未知选项")

	root, cfg := e2eFixture(t)
	out, stderr, code := e2eRun(t, "list", "--root", root, "--config", cfg, "--json")
	require.Zero(t, code, stderr)
	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	translated, stderr, code := e2eRun(t, "list", "--root", root, "--config", cfg, "--json")
	require.Zero(t, code, stderr)
	require.Equal(t, out, translated)
	help, stderr, code := e2eRun(t, "list", "--config", cfg, "--help")
	require.Zero(t, code, stderr)
	require.Contains(t, help, "用法：")
	completionZH, stderr, code := e2eRun(t, "__complete", "ins")
	require.Zero(t, code, stderr)
	require.Contains(t, completionZH, "install")
	t.Setenv("LC_ALL", "en_US.UTF-8")
	completionEN, stderr, code := e2eRun(t, "__complete", "ins")
	require.Zero(t, code, stderr)
	require.Equal(t, completionEN, completionZH)

	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	help, stderr, code = e2eRun(t, "list", "--config", en, "--help")
	require.Zero(t, code, stderr)
	require.Contains(t, help, "Usage:")
	require.NoError(t, os.Remove(filepath.Join(en, "config.yaml")))
	help, stderr, code = e2eRun(t, "list", "--config", en, "--help")
	require.Zero(t, code, stderr)
	require.Contains(t, help, "用法：")
}

func TestE2EPlanAppliesAcrossLanguages(t *testing.T) {
	for _, pair := range []struct{ before, after string }{
		{"en_US.UTF-8", "zh_CN.UTF-8"},
		{"zh_CN.UTF-8", "en_US.UTF-8"},
	} {
		t.Run(pair.before, func(t *testing.T) {
			base := t.TempDir()
			t.Setenv("HOME", filepath.Join(base, "home"))
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "xdg"))
			t.Setenv("SKM_ROOT", "")
			t.Setenv("SKM_PLUGINS_DIR", "")
			t.Setenv("LC_ALL", pair.before)
			repo, cfg, project := filepath.Join(base, "repo"), filepath.Join(base, "cfg"), filepath.Join(base, "project")
			writeTestFile(t, repo, "skills/local/review/SKILL.md", "---\nname: review\ndescription: Fixture\n---\n")
			require.NoError(t, os.Mkdir(cfg, 0o755))
			output, err := exec.Command("git", "init", "-q", project).CombinedOutput()
			require.NoError(t, err, string(output))
			run := func(args ...string) (string, string, int) {
				t.Helper()
				return e2eRun(t, append(args, "--root", repo, "--config", cfg, "--json")...)
			}
			_, stderr, code := run("directory", "add", "fixture="+project)
			require.Zero(t, code, stderr)
			args := []string{"plan", "--add", "review", "--target", "codex", "--directory", "fixture", "--allow-unignored"}
			plan, stderr, code := run(args...)
			require.Zero(t, code, stderr)
			t.Setenv("LC_ALL", pair.after)
			other, stderr, code := run(args...)
			require.Zero(t, code, stderr)
			require.Equal(t, plan, other)
			writeTestFile(t, base, "plan.json", plan)
			file := filepath.Join(base, "plan.json")
			out, stderr, code := run("apply", "--plan", file)
			require.Zero(t, code, stderr)
			items := e2eJSON(t, out)["items"].([]any)
			require.Equal(t, "installed", items[0].(map[string]any)["status"])
			_, stderr, code = run("apply", "--plan", file)
			require.Equal(t, 1, code)
			require.Contains(t, stderr, "installation plan is stale")
		})
	}
}
