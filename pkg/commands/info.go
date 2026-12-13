package commands

import (
	"fmt"
	"os"

	"github.com/alswl/skm/skm/pkg/common"
	"github.com/alswl/skm/skm/pkg/services"
	"github.com/spf13/cobra"
)

// infoReport is the entry detail report (contract/cli-json.md).
type infoReport struct {
	Type         common.EntryKind  `json:"type"`
	Path         string            `json:"path"`
	UpstreamPath string            `json:"upstream_path,omitempty"` // set when Path is a fork
	Version      *string           `json:"version"`
	Frontmatter  map[string]string `json:"frontmatter"`
	Files        []string          `json:"files"`
}

var infoCmd = &cobra.Command{
	Use:     "info NAME",
	Short:   "Show entry metadata, files and marker frontmatter",
	Example: "  skm info review --json",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		svc, err := servicesFor(cmd)
		if err != nil {
			return err
		}
		entry, err := svc.ResolveEntry(args[0])
		if err != nil {
			return common.Diagnosticf("repo.info_lookup", "info: %w", err)
		}
		if entry == nil {
			return common.WithExitCode(common.Diagnosticf("repo.info_missing", "info: entry %q not found", args[0]), common.ExitObject)
		}
		rep, err := buildInfoReport(svc, entry)
		if err != nil {
			return common.WithExitCode(err, common.ExitObject)
		}
		if flagJSON {
			return printJSON(cmd, rep)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "%s (%s)\n", rep.Path, startupTranslation.Text(string(rep.Type)))
		if rep.UpstreamPath != "" {
			fmt.Fprintf(cmd.OutOrStdout(), startupTranslation.Text("  fork of %s\n"), rep.UpstreamPath)
		}
		for _, f := range rep.Files {
			fmt.Fprintln(cmd.OutOrStdout(), "  "+f)
		}
		return nil
	},
}

func init() { rootCmd.AddCommand(infoCmd) }

func buildInfoReport(svc *services.Services, e *common.Entry) (*infoReport, error) {
	rep := &infoReport{
		Type:         e.Kind,
		Path:         e.Path,
		UpstreamPath: e.UpstreamPath,
		Version:      e.Version,
		Frontmatter:  map[string]string{},
		Files:        svc.EntryFiles(e.Path),
	}
	if rep.Files == nil {
		rep.Files = []string{}
	}
	data, err := os.ReadFile(e.MarkerPath())
	if err != nil {
		return nil, common.Diagnosticf("repo.info_marker", "info: read marker: %w", err)
	}
	fm, _, err := svc.EntryFrontmatter(data)
	if err != nil {
		return nil, common.Diagnosticf("repo.info_frontmatter", "info: parse frontmatter: %w", err)
	}
	rep.Frontmatter["name"] = fm.Name
	rep.Frontmatter["description"] = fm.Description
	if fm.Version != nil && *fm.Version != "" {
		rep.Frontmatter["version"] = *fm.Version
	}
	return rep, nil
}
