//go:build !darwin && !linux

package dal

import (
	"github.com/alswl/skm/skm/pkg/common"
)

func InspectMachineLink(root, relative string) (MachineLinkIdentity, error) {
	return MachineLinkIdentity{}, common.Diagnosticf("dal.link_inspect_platform", "%w: safe link inspection is unavailable on this platform", common.ErrMachineRenameUnavailable)
}

func RemoveMachineLink(root, relative string, expected MachineLinkIdentity) error {
	return common.Diagnosticf("dal.link_remove_platform", "safe link removal is unavailable on this platform")
}
