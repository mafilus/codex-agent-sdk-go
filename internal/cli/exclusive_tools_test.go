package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mafilus/codex-agent-sdk-go/internal/config"
	sdkerrors "github.com/mafilus/codex-agent-sdk-go/internal/errors"
	"github.com/stretchr/testify/require"
)

func TestExclusiveSDKToolsCLIVersionCannotBeSkipped(t *testing.T) {
	t.Setenv("CODEX_CLI_SKIP_VERSION_CHECK", "1")
	for _, version := range []string{"0.146.1", "0.177.3", "0.179.0", "0.180.0", "0.179.0-alpha.1"} {
		t.Run(version, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "codex")
			require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\nprintf 'codex-cli "+version+"\\n'\n"), 0o700))
			err := ValidateExclusiveSDKToolsCLI(t.Context(), path, &config.Options{ExclusiveSDKTools: true, SkipVersionCheck: true})
			if version == "0.179.0" {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, sdkerrors.ErrUnsupportedOption)
			}
		})
	}
}
