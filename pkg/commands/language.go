package commands

import (
	"encoding/csv"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/alswl/skm/skm/pkg/config"
	"github.com/alswl/skm/skm/pkg/i18n"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var startupTranslation i18n.Translator

// previewFlag preserves pflag's argument consumption without invoking command
// setters or changing the flags Cobra will use for real execution.
type previewFlag struct {
	kind            string
	value           string
	tolerateInvalid bool
}

func (v *previewFlag) Type() string   { return v.kind }
func (v *previewFlag) String() string { return v.value }
func (v *previewFlag) Set(s string) error {
	switch v.kind {
	case "bool":
		if _, err := strconv.ParseBool(s); err != nil {
			if v.tolerateInvalid {
				return nil
			}
			return err
		}
	case "stringSlice":
		if s != "" {
			if _, err := csv.NewReader(strings.NewReader(s)).Read(); err != nil {
				if v.tolerateInvalid {
					return nil
				}
				return err
			}
		}
	}
	v.value = s
	return nil
}

func previewFlags(cmd *cobra.Command, args []string, tolerant bool) *pflag.FlagSet {
	flags := pflag.NewFlagSet(cmd.Name(), pflag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.ParseErrorsAllowlist = pflag.ParseErrorsAllowlist(cmd.FParseErrWhitelist)
	if tolerant {
		flags.ParseErrorsAllowlist.UnknownFlags = true
	}
	copyFlag := func(flag *pflag.Flag) {
		if flags.Lookup(flag.Name) != nil {
			return
		}
		copy := *flag
		copy.Value = &previewFlag{kind: flag.Value.Type(), tolerateInvalid: tolerant}
		copy.Changed = false
		copy.Deprecated = ""
		copy.ShorthandDeprecated = ""
		flags.AddFlag(&copy)
	}
	cmd.Flags().VisitAll(copyFlag)
	cmd.InheritedFlags().VisitAll(copyFlag)
	_ = flags.Parse(args)
	return flags
}

func startupOptions(root *cobra.Command, args []string, getenv func(string) string) (i18n.Translator, bool) {
	cmd, rest, _ := root.Find(args)
	var configDir string
	var wantsJSON bool
	if cmd != nil && !cmd.DisableFlagParsing {
		cmd.InitDefaultHelpFlag()
		cmd.InitDefaultVersionFlag()
		// Preserve the existing config lookup on incomplete invocations.
		if flag := previewFlags(cmd, rest, false).Lookup("config"); flag != nil && flag.Changed {
			configDir = flag.Value.String()
		}
		// Resolve output intent even when Cobra stops on an earlier error.
		// pflag still consumes known option values and honors the -- boundary.
		if flag := previewFlags(cmd, rest, true).Lookup("json"); flag != nil {
			wantsJSON, _ = strconv.ParseBool(flag.Value.String())
		}
	}
	return i18n.Startup(config.StartupLanguage(configDir), getenv), wantsJSON
}

func installLocalizedHelp(root *cobra.Command, tr i18n.Translator) func() {
	if !tr.Chinese() {
		return func() {}
	}
	original := root.HelpFunc()
	root.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		usage := cmd.UsageTemplate()
		localizedUsage := strings.NewReplacer(
			"Usage:", "用法：", "Aliases:", "别名：", "Examples:", "示例：",
			"Available Commands:", "可用命令：", "Additional Commands:", "其他命令：",
			"Global Flags:", "全局选项：", "Flags:", "选项：", "Help Topics:", "帮助主题：",
			"Use \"{{.CommandPath}} [command] --help\" for more information about a command.",
			"使用 \"{{.CommandPath}} [command] --help\" 查看命令详情。",
		).Replace(usage)
		cmd.SetUsageTemplate(localizedUsage)
		defer cmd.SetUsageTemplate(usage)

		restore := localizeHelpMetadata(cmd, tr)
		defer restore()
		original(cmd, args)
	})
	return func() { root.SetHelpFunc(original) }
}

func localizeHelpMetadata(cmd *cobra.Command, tr i18n.Translator) func() {
	var restorers []func()
	for _, item := range append([]*cobra.Command{cmd}, cmd.Commands()...) {
		short, long := item.Short, item.Long
		item.Short, item.Long = tr.Text(short), tr.Text(long)
		key := "help.long." + item.CommandPath()
		if translated := tr.Text(key); translated != key {
			item.Long = translated
		}
		if item.Name() == "help" && item.Short == short {
			item.Short = "显示命令帮助"
		}
		if item.Name() == "completion" && item.Short == short {
			item.Short = "生成 shell 补全脚本"
		}
		restorers = append(restorers, func() { item.Short, item.Long = short, long })
	}
	localizeFlag := func(flag *pflag.Flag) {
		usage := flag.Usage
		flag.Usage = tr.Text(usage)
		if flag.Name == "help" {
			flag.Usage = "显示 " + cmd.Name() + " 的帮助"
		}
		restorers = append(restorers, func() { flag.Usage = usage })
	}
	cmd.NonInheritedFlags().VisitAll(localizeFlag)
	cmd.InheritedFlags().VisitAll(localizeFlag)
	return func() {
		for i := len(restorers) - 1; i >= 0; i-- {
			restorers[i]()
		}
	}
}

var (
	commandUnknown = regexp.MustCompile(`^unknown command ("(?:[^"\\]|\\.)*") for ("(?:[^"\\]|\\.)*")`)
	commandArity   = regexp.MustCompile(`^(accepts|requires at least|accepts at most) ([0-9]+) arg\(s\), received ([0-9]+)$`)
)

func translateCommandError(err error, tr i18n.Translator) string {
	output := tr.Error(err)
	if !tr.Chinese() || output != err.Error() {
		return output
	}
	if parts := commandUnknown.FindStringSubmatch(output); len(parts) != 0 {
		tail := output[len(parts[0]):]
		if suggestions, ok := strings.CutPrefix(tail, "\n\nDid you mean this?\n"); ok {
			tail = "\n\n" + tr.Text("Did you mean this?") + "\n" + suggestions
		}
		return parts[2] + " 的未知命令 " + parts[1] + tail
	}
	if parts := commandArity.FindStringSubmatch(output); len(parts) != 0 {
		qualifier := ""
		switch parts[1] {
		case "requires at least":
			qualifier = "至少"
		case "accepts at most":
			qualifier = "最多"
		}
		return "命令需要" + qualifier + " " + parts[2] + " 个参数，收到 " + parts[3] + " 个"
	}
	for _, prefix := range []struct{ source, translated string }{
		{"unknown command ", "未知命令 "},
		{"unknown flag: ", "未知选项："},
		{"unknown shorthand flag: ", "未知简写选项："},
		{"flag needs an argument: ", "选项需要参数："},
		{"invalid argument ", "无效参数 "},
	} {
		if rest, ok := strings.CutPrefix(output, prefix.source); ok {
			return prefix.translated + rest
		}
	}
	return output
}
