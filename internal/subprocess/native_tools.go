package subprocess

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mafilus/codex-agent-sdk-go/internal/config"
	sdkerrors "github.com/mafilus/codex-agent-sdk-go/internal/errors"
)

// applyNativeToolControls clamps thread overrides after process configuration.
// Legacy embedded profiles are not supported by the qualified CLI; refuse them
// instead of allowing an unverified profile precedence to re-enable a tool.
func (a *AppServerAdapter) applyNativeToolControls(ctx context.Context, params map[string]any) error {
	opts := a.options
	if opts == nil || len(opts.DisabledNativeTools) == 0 {
		return nil
	}
	if err := config.ValidateNativeToolOptions(opts); err != nil {
		return err
	}
	overrides, err := config.NativeToolOverrides(opts)
	if err != nil {
		return err
	}
	cwd, _ := params["cwd"].(string)
	if cwd == "" {
		cwd, err = os.Getwd()
		if err != nil {
			return fmt.Errorf("resolve native tool policy working directory: %w", err)
		}
	}
	cwd, err = filepath.Abs(cwd)
	if err != nil {
		return fmt.Errorf("resolve native tool policy working directory: %w", err)
	}
	params["cwd"] = cwd
	resp, err := a.inner.SendRequest(ctx, "config/read", map[string]any{"includeLayers": false, "cwd": cwd})
	if err != nil {
		return fmt.Errorf("read native tool configuration: %w", err)
	}
	if resp == nil {
		return fmt.Errorf("read native tool configuration: missing response")
	}
	var effective struct {
		Config map[string]json.RawMessage `json:"config"`
	}
	if err := json.Unmarshal(resp.Result, &effective); err != nil {
		return fmt.Errorf("decode native tool configuration: %w", err)
	}
	if effective.Config == nil {
		return fmt.Errorf("read native tool configuration: missing config object")
	}
	var profile *string
	if raw, exists := effective.Config["profile"]; exists {
		if err := json.Unmarshal(raw, &profile); err != nil {
			return fmt.Errorf("decode native tool configuration profile: %w", err)
		}
	}
	if profile != nil {
		return fmt.Errorf("%w: native tool disables cannot qualify legacy embedded profiles", sdkerrors.ErrUnsupportedOption)
	}
	if err := a.checkNativeToolRequirements(ctx, overrides); err != nil {
		return err
	}
	cfg, _ := params["config"].(map[string]any)
	cfg = cloneAnyMap(cfg)
	if cfg == nil {
		cfg = make(map[string]any)
	}
	for key, value := range overrides {
		cfg[key] = value
	}
	params["config"] = cfg
	return nil
}

// Managed feature requirements override user configuration in Codex. Reject
// conflicting mandatory enables instead of claiming the requested false won.
func (a *AppServerAdapter) checkNativeToolRequirements(ctx context.Context, overrides map[string]any) error {
	resp, err := a.inner.SendRequest(ctx, "configRequirements/read", map[string]any{})
	if err != nil {
		return fmt.Errorf("read native tool requirements: %w", err)
	}
	if resp == nil {
		return fmt.Errorf("read native tool requirements: missing response")
	}
	var result map[string]json.RawMessage
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		return fmt.Errorf("decode native tool requirements: %w", err)
	}
	raw, exists := result["requirements"]
	if !exists {
		return fmt.Errorf("read native tool requirements: missing requirements field")
	}
	var requirements *struct {
		Features map[string]bool `json:"featureRequirements"`
		WebModes []string        `json:"allowedWebSearchModes"`
	}
	if err := json.Unmarshal(raw, &requirements); err != nil {
		return fmt.Errorf("decode native tool requirements: %w", err)
	}
	if requirements == nil {
		return nil
	}
	for key, value := range overrides {
		if feature, found := strings.CutPrefix(key, "features."); found && value == false && requirements.Features[feature] {
			return fmt.Errorf("%w: managed policy requires native feature %q enabled", sdkerrors.ErrUnsupportedOption, feature)
		}
		if key == "web_search" && requirements.WebModes != nil && !slices.Contains(requirements.WebModes, "disabled") {
			return fmt.Errorf("%w: managed policy does not allow disabling web search", sdkerrors.ErrUnsupportedOption)
		}
	}
	return nil
}
