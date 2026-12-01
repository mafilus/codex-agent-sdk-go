package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/mafilus/codex-agent-sdk-go/internal/config"
	sdkerrors "github.com/mafilus/codex-agent-sdk-go/internal/errors"
	"github.com/stretchr/testify/require"
)

func TestNativeToolArgsAreRealBackendSwitches(t *testing.T) {
	args, err := BuildNativeToolArgs(&config.Options{DisabledNativeTools: []string{"exec_command", "write_stdin", "web_search", "view_image", "update_plan"}})
	require.NoError(t, err)
	require.Equal(t, []string{"-c", "features.shell_tool=false", "-c", "features.view_image=false", "-c", "tools.update_plan.enabled=false", "-c", `web_search="disabled"`}, args)
	_, err = BuildNativeToolArgs(&config.Options{DisabledNativeTools: []string{"shell", "apply_patch"}})
	require.ErrorIs(t, err, sdkerrors.ErrUnsupportedOption, "unsupported names must not produce partial controls")
}

func TestNativeToolVersionCannotBeSkipped(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX version fixture")
	}
	for _, version := range []string{"0.103.0", "0.170.0", "0.171.0", "0.172.0", "unparseable"} {
		t.Run(version, func(t *testing.T) {
			binary := filepath.Join(t.TempDir(), "codex")
			require.NoError(t, os.WriteFile(binary, []byte(fmt.Sprintf("#!/bin/sh\nprintf 'codex-cli %s\\n'\n", version)), 0o700))
			opts := &config.Options{DisabledNativeTools: []string{"view_image"}, SkipVersionCheck: true, Env: map[string]string{"CODEX_CLI_SKIP_VERSION_CHECK": "1"}}
			err := ValidateNativeToolVersion(t.Context(), binary, opts)
			if version == "0.171.0" || version == "0.172.0" {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, sdkerrors.ErrUnsupportedOption)
			}
		})
	}
}
