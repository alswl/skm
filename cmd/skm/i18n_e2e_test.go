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

func TestE2ELocalizedProviderAndPluginFailures(t *testing.T) {
	base := t.TempDir()
	t.Setenv("HOME", filepath.Join(base, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "xdg"))
	t.Setenv("SKM_ROOT", "")
	cfg, repo := filepath.Join(base, "config"), filepath.Join(base, "repo")
	writeTestFile(t, repo, "skills/local/demo/SKILL.md", "---\nname: demo\ndescription: Demo\n---\n")
	pluginRoot := filepath.Join(base, "plugins")
	t.Setenv("SKM_PLUGINS_DIR", pluginRoot)
	for _, family := range []string{"providers", "targets"} {
		rel := filepath.Join(family, "broken")
		writeTestFile(t, pluginRoot, rel, "#!/bin/sh\nprintf 'fixture: invalid response\\n'\n")
		require.NoError(t, os.Chmod(filepath.Join(pluginRoot, rel), 0o755))
	}
	stub := filepath.Join(base, "bin")
	writeTestFile(t, stub, "git", "#!/bin/sh\nprintf 'FIXTURE git offline\\n' >&2\nexit 128\n")
	require.NoError(t, os.Chmod(filepath.Join(stub, "git"), 0o755))
	t.Setenv("PATH", stub+string(os.PathListSeparator)+os.Getenv("PATH"))
	run := func(locale string, args ...string) (string, string, int) {
		t.Helper()
		t.Setenv("LC_ALL", locale)
		return e2eRun(t, append(args, "--config", cfg, "--root", repo)...)
	}
	_, stderr, code := run("zh_CN.UTF-8", "import", "https://github.com/fixture/offline.git", "--provider", "github")
	require.Equal(t, 2, code)
	require.Contains(t, stderr, "git 克隆")
	require.Contains(t, stderr, "FIXTURE git offline")
	out, stderr, code := run("zh_CN.UTF-8", "provider", "list")
	require.Zero(t, code, stderr)
	require.Contains(t, out, "JSON 响应无效")
	require.Contains(t, stderr, "加载插件失败")
	require.Contains(t, stderr, "加载目标插件失败")
	en, _, code := run("en_US.UTF-8", "provider", "list", "--json")
	require.Zero(t, code)
	zh, stderr, code := run("zh_CN.UTF-8", "provider", "list", "--json")
	require.Zero(t, code)
	require.Equal(t, en, zh)
	providers := e2eJSON(t, zh)["providers"].([]any)
	report := providers[len(providers)-1].(map[string]any)
	diagnostic := report["error"].(map[string]any)
	require.Equal(t, "protocol_error", diagnostic["code"])
	require.Contains(t, stderr, "invalid JSON response")
}

func TestE2EParseErrorLanguageFollowsJSONIntent(t *testing.T) {
	base := t.TempDir()
	t.Setenv("HOME", filepath.Join(base, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "xdg"))
	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	const unknown = "--made-up-review-flag"
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"JSON after error", []string{unknown, "--json"}, "unknown flag: " + unknown},
		{"JSON before error", []string{"--json", unknown}, "unknown flag: " + unknown},
		{"JSON explicit true", []string{unknown, "--json=true"}, "unknown flag: " + unknown},
		{"JSON disabled", []string{unknown, "--json=false"}, "未知选项：" + unknown},
		{"last setting wins", []string{"--json", unknown, "--json=false"}, "未知选项：" + unknown},
		{"after delimiter", []string{unknown, "--", "--json"}, "未知选项：" + unknown},
		{"used as separate value", []string{"--root", "--json", unknown}, "未知选项：" + unknown},
		{"used as equals value", []string{"--root=--json", unknown}, "未知选项：" + unknown},
		{"value after error", []string{unknown, "--root", "--json"}, "未知选项：" + unknown},
		{"plain human", []string{unknown}, "未知选项：" + unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, stderr, code := e2eRun(t, append([]string{"list"}, tc.args...)...)
			require.Equal(t, 2, code)
			require.Empty(t, out)
			require.Equal(t, "skm: "+tc.want+"\n", stderr)
		})
	}

	out, stderr, code := e2eRun(t, "shares", "--help")
	require.Equal(t, 2, code)
	require.Empty(t, out)
	require.Equal(t, "skm: \"skm\" 的未知命令 \"shares\"\n\n你是否想使用以下命令？\n\tshare\n\n", stderr)
	t.Setenv("LC_ALL", "en_US.UTF-8")
	out, stderr, code = e2eRun(t, "shares", "--help")
	require.Equal(t, 2, code)
	require.Empty(t, out)
	require.Equal(t, "skm: unknown command \"shares\" for \"skm\"\n\nDid you mean this?\n\tshare\n\n", stderr)
}
