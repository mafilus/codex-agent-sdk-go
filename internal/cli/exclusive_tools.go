package cli

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/mafilus/codex-agent-sdk-go/internal/config"
	sdkerrors "github.com/mafilus/codex-agent-sdk-go/internal/errors"
)

// ValidateExclusiveSDKToolsCLI requires the qualified release. Neither ordinary
// version-skip option bypasses this check; future engines require qualification.
func ValidateExclusiveSDKToolsCLI(ctx context.Context, path string, opts *config.Options) error {
	if opts == nil || !opts.ExclusiveSDKTools {
		return nil
	}
	vctx, cancel := context.WithTimeout(ctx, VersionCheckTimeout)
	defer cancel()
	cmd := exec.CommandContext(vctx, path, "--version")
	cmd.Env = BuildEnvironment(opts)
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || strings.TrimSpace(string(out)) != "codex-cli 0.179.0" {
		return fmt.Errorf("%w: exclusive SDK tools require qualified Codex CLI 0.179.0", sdkerrors.ErrUnsupportedOption)
	}
	return nil
}
