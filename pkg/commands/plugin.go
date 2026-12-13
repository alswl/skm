package commands

import (
	"fmt"

	"github.com/spf13/cobra"
)

var pluginCmd = &cobra.Command{
	Use:   "plugin",
	Short: "Manage installed provider/target plugins",
	Long: `Install a local plugin executable into ~/.config/skm/plugins, list what is
installed there, and remove one again — instead of symlinking by hand.

A plugin is linked, not copied, so edits in your own checkout take effect
immediately.`,
}

var pluginAddCmd = &cobra.Command{
	Use:   "add <path>",
	Short: "Link a local plugin executable into the plugin directory",
	Long: `Link a local plugin executable into the plugin directory.

A target plugin is an install strategy, not a target: linking it alone adds
nothing to ` + "`skm target list`" + `. When the plugin declares a target_path in its
capability answer, the matching target is registered in config.yaml here (and
updated with --force); otherwise the ` + "`skm target add`" + ` command to run is
printed.`,
	Example: `  skm plugin add ~/ws/skills/skm/plugins/providers/ali-skills
  skm plugin add ~/bin/my-target --kind target --name acme-target`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		svc, err := deployServicesFor(cmd)
		if err != nil {
			return err
		}
		info, err := svc.PluginAdd(args[0], pluginKind, pluginName, flagForce)
		if err != nil {
			return err
		}
		if flagJSON {
			return printJSON(cmd, map[string]any{"added": info, "success": true})
		}
		fmt.Fprintf(cmd.OutOrStdout(), startupTranslation.Text("added %s %s -> %s\n"), info.Kind, info.Path, info.Source)
		if info.Target != nil {
			fmt.Fprintf(cmd.OutOrStdout(), startupTranslation.Text("registered target %s -> %s\n"), info.Target.Name, info.Target.Path)
		}
		if info.Hint != "" {
			fmt.Fprintf(cmd.OutOrStdout(), "%s\n", startupTranslation.ErrorText(info.Hint, info.HintDiagnostic))
		}
		return nil
	},
}

var pluginListCmd = &cobra.Command{
	Use:     "list",
	Short:   "List plugins installed in the plugin directory",
	Example: "  skm plugin list --json",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		svc, err := deployServicesFor(cmd)
		if err != nil {
			return err
		}
		rep := svc.PluginList()
		if flagJSON {
			return printJSON(cmd, rep)
		}
		for _, p := range rep.Plugins {
			state := ""
			if p.Broken {
				state = startupTranslation.Text("  (broken)")
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%-10s %-16s %s%s\n", startupTranslation.Text(p.Kind), p.Name, orDashStr(p.Source), state)
		}
		return nil
	},
}

var pluginRemoveCmd = &cobra.Command{
	Use:     "remove <name>",
	Short:   "Remove a plugin from the plugin directory",
	Example: "  skm plugin remove ali-skills --kind provider",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		svc, err := deployServicesFor(cmd)
		if err != nil {
			return err
		}
		info, err := svc.PluginRemove(args[0], pluginKind, flagForce)
		if err != nil {
			return err
		}
		if flagJSON {
			return printJSON(cmd, map[string]any{"removed": info, "success": true})
		}
		fmt.Fprintf(cmd.OutOrStdout(), startupTranslation.Text("removed %s %s\n"), info.Kind, info.Path)
		return nil
	},
}

var (
	pluginKind string
	pluginName string
)

func init() {
	pluginAddCmd.Flags().StringVar(&pluginKind, "kind", "", "provider or target (inferred from a providers/ or targets/ source directory)")
	pluginAddCmd.Flags().StringVar(&pluginName, "name", "", "name to install under (default: the file's name)")
	pluginRemoveCmd.Flags().StringVar(&pluginKind, "kind", "", "provider or target (needed only when both kinds share the name)")
	pluginCmd.AddCommand(pluginAddCmd, pluginListCmd, pluginRemoveCmd)
	rootCmd.AddCommand(pluginCmd)
}
