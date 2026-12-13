package widgets

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/require"

	"github.com/alswl/skm/skm/pkg/i18n"
)

func TestConfirmDiffWrapsLongPaths(t *testing.T) {
	path := "/" + strings.Repeat("long-directory/", 8) + "final-skill"
	c := &Confirm{Diff: "install " + path, ShowDiff: true}
	view := ConfirmView(40, 15, "", c)
	require.Contains(t, view, "final-skill")
}

func TestLocalizedConfirmationKeepsActionsVisible(t *testing.T) {
	tr := i18n.Startup("zh-CN", func(string) string { return "" })
	c := &Confirm{
		Prompt:              strings.Repeat("关键安装位置\n", 15) + "最后一个安装位置",
		OnBack:              func() {},
		OnIncludeGitVisible: func() {},
		OnSetPath:           func() {},
		OnToggleDeclaration: func() {},
	}
	for _, width := range []int{40, 80} {
		view := LocalizedConfirmView(width, 12, "", c, tr)
		lines := strings.Split(view, "\n")
		require.Len(t, lines, 12)
		require.Contains(t, view, "[y] 确认")
		require.Contains(t, view, "[n/esc/q] 取消")
		require.Contains(t, view, "[p] 设置本地路径")
		require.Contains(t, view, "[j/k] 滚动")
		for _, line := range lines {
			require.Equal(t, width, lipgloss.Width(line))
		}
		c.PromptOffset = 99
		require.Contains(t, LocalizedConfirmView(width, 12, "", c, tr), "最后一个安装位置")
		c.PromptOffset = 0
	}
}
