//go:build !darwin && !linux

package dal

import "github.com/alswl/skm/skm/pkg/common"

// CreateMachineLink fails closed where the required path primitives are unavailable.
func CreateMachineLink(root, relative, source string) error {
	return common.Diagnosticf("dal.link_create_platform", "safe machine link creation is unavailable on this platform")
}
