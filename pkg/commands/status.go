package commands

import (
	"fmt"

	"github.com/alswl/skm/skm/pkg/common"
	"github.com/alswl/skm/skm/pkg/services"
	"github.com/spf13/cobra"
)

// statusReport is the single-entry health report (contract/cli-json.md). The
// CLI always reports modified as "unknown".
type statusReport struct {
	Path            string        `json:"path"`
	UpstreamPath    string        `json:"upstream_path,omitempty"` // set when Path is a fork
	Status          common.Status `json:"status"`
	Address         *string       `json:"address"`
	Installed       bool          `json:"installed"`
	LinkHealthy     bool          `json:"link_healthy"`
	DanglingTargets []string      `json:"dangling_targets"`
	Modified        string        `json:"modified"`
	Version         *string       `json:"version"`
	Error           *string       `json:"error"`
}

var statusCmd = &cobra.Command{
	Use:     "status NAME",
	Short:   "Show the health of a single entry across targets",
	Example: "  skm status review --json",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		svc, err := servicesFor(cmd)
		if err != nil {
			return err
		}
		entry, err := svc.ResolveEntry(args[0])
		if err != nil {
			return common.Diagnosticf("repo.status_lookup", "status: %w", err)
		}
		if entry == nil {
			return common.WithExitCode(common.Diagnosticf("repo.status_missing", "status: entry %q not found", args[0]), common.ExitObject)
		}
		rep := buildStatusReport(svc, entry)
		if flagJSON {
			return printJSON(cmd, rep)
		}
		fmt.Fprintf(cmd.OutOrStdout(), startupTranslation.Text("%s: %s (installed=%v link_healthy=%v)\n"), startupTranslation.Text(string(rep.Status)), rep.Path, rep.Installed, rep.LinkHealthy)
		if len(rep.DanglingTargets) > 0 {
			fmt.Fprintf(cmd.OutOrStdout(), startupTranslation.Text("dangling targets: %v\n"), rep.DanglingTargets)
		}
		return nil
	},
}

func init() { rootCmd.AddCommand(statusCmd) }

func buildStatusReport(svc *services.Services, e *common.Entry) *statusReport {
	rep := &statusReport{
		Path:            e.Path,
		UpstreamPath:    e.UpstreamPath,
		Status:          e.Status,
		Version:         e.Version,
		Error:           e.Error,
		Modified:        "unknown",
		DanglingTargets: []string{},
	}
	if e.Origin != nil {
		rep.Address = &e.Origin.Address
	}
	// Archived entries are never installed (models.go), so they have no
	// install state to probe.
	healthy := true
	dangling := []string{}
	if e.Status != common.StatusArchived {
		for _, t := range svc.Installer.Targets(e) {
			switch svc.Installer.State(e, t) {
			case common.InstallInstalled:
				rep.Installed = true
			case common.InstallDangling:
				healthy = false
				dangling = append(dangling, t.Name)
			case common.InstallConflict:
				healthy = false
			}
		}
	}
	rep.LinkHealthy = healthy
	rep.DanglingTargets = dangling
	return rep
}
