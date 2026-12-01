package cli

import (
	"context"
	"fmt"
	"maps"
	"os/exec"
	"slices"
	"strconv"

	"github.com/mafilus/codex-agent-sdk-go/internal/config"
	sdkerrors "github.com/mafilus/codex-agent-sdk-go/internal/errors"
)

const nativeToolsMinimumVersion = "0.171.0"

// BuildNativeToolArgs serializes validated backend-native switches as TOML.
func BuildNativeToolArgs(opts *config.Options) ([]string, error) {
	if err := config.ValidateNativeToolOptions(opts); err != nil {
		return nil, err
	}
	overrides, err := config.NativeToolOverrides(opts)
	if err != nil {
		return nil, err
	}
	var args []string
	for _, key := range slices.Sorted(maps.Keys(overrides)) {
		value := fmt.Sprint(overrides[key])
		if s, ok := overrides[key].(string); ok {
			value = strconv.Quote(s)
		}
		args = append(args, "-c", key+"="+value)
	}
	return args, nil
}

// ValidateNativeToolVersion is mandatory for native controls: old Codex versions
// can silently ignore newer config keys. Ordinary discovery only warns about
// versions, so its skip settings cannot replace this enforcement check.
func ValidateNativeToolVersion(ctx context.Context, cliPath string, opts *config.Options) error {
	if opts == nil || len(opts.DisabledNativeTools) == 0 {
		return nil
	}
	vctx, cancel := context.WithTimeout(ctx, VersionCheckTimeout)
	defer cancel()
	cmd := exec.CommandContext(vctx, cliPath, "--version")
	cmd.Env = BuildEnvironment(opts)
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("%w: cannot verify CLI version for native tool disables: %w", sdkerrors.ErrUnsupportedOption, err)
	}
	version := parseVersion(string(out))
	if version == "" || compareVersions(version, nativeToolsMinimumVersion) < 0 {
		return fmt.Errorf("%w: native tool disables require Codex CLI %s+ (observed version %q)", sdkerrors.ErrUnsupportedOption, nativeToolsMinimumVersion, version)
	}
	return nil
}
