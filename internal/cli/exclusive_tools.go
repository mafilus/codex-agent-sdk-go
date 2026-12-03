package cli

import (
	"context"
	"fmt"
	"os/exec"
)

// ValidateExclusiveSDKToolsCLI fails closed: the empty-environment tool catalog
// is qualified on this exact release. Newer releases can expose native tools
// independently of environment access and must be qualified separately.
func ValidateExclusiveSDKToolsCLI(ctx context.Context, path string) error {
	ctx, cancel := context.WithTimeout(ctx, VersionCheckTimeout)
	defer cancel()
	output, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil || parseVersion(string(output)) != "0.146.1" {
		return fmt.Errorf("exclusive SDK tools require qualified Codex CLI 0.146.1")
	}
	return nil
}
