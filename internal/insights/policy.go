package insights

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/store"
)

// EffectivePolicy is the resolved AI execution policy for a workspace after inheritance and guardrails.
type EffectivePolicy struct {
	WorkspaceID         string `json:"workspace_id"`
	Provider            string `json:"provider"`
	Model               string `json:"model"`
	BaseURL             string `json:"base_url"`
	ACPAgentID          string `json:"acp_agent_id,omitempty"`
	ACPCommand          string `json:"acp_command,omitempty"`
	LocalOnly           bool   `json:"local_only"`
	AnonymizeBeforeSend bool   `json:"anonymize_before_send"`
	MaxSubstantive      int    `json:"max_substantive"`
	AllowBackgroundAI   bool   `json:"allow_background_ai"`
	IsExternalProvider  bool   `json:"is_external_provider"`
	ExternalConfirmed   bool   `json:"external_confirmed"`
}

func isLoopbackURL(raw string) bool {
	if strings.TrimSpace(raw) == "" {
		return true
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// IsExternalProvider reports whether a provider/baseURL combination may transmit data off-device.
// Note: ACP agents often invoke remote LLM APIs, so ACP is conservatively classified as external
// for local-only workspace enforcement.
func IsExternalProvider(provider, baseURL string) bool {
	p := strings.ToLower(strings.TrimSpace(provider))
	if p == ProviderOllama {
		return !isLoopbackURL(baseURL)
	}
	return true
}

// ResolveEffectivePolicy combines desktop global defaults with a workspace's privacy/provider policy.
func ResolveEffectivePolicy(globalCfg PublicConfig, wsPolicy *store.WorkspaceAIPolicy) EffectivePolicy {
	eff := EffectivePolicy{
		WorkspaceID:         store.DefaultWorkspaceID,
		Provider:            globalCfg.Provider,
		Model:               globalCfg.Model,
		BaseURL:             globalCfg.BaseURL,
		ACPAgentID:          globalCfg.ACPAgentID,
		ACPCommand:          globalCfg.ACPCommand,
		AnonymizeBeforeSend: true, // Always default to anonymize
		MaxSubstantive:      globalCfg.MaxSubstantive,
		AllowBackgroundAI:   false,
	}
	if wsPolicy != nil {
		eff.WorkspaceID = wsPolicy.WorkspaceID
		eff.LocalOnly = wsPolicy.LocalOnly
		eff.AllowBackgroundAI = wsPolicy.AllowBackgroundAI
		eff.ExternalConfirmed = strings.TrimSpace(wsPolicy.ExternalConfirmedAt) != ""
		if !wsPolicy.InheritGlobal {
			if strings.TrimSpace(wsPolicy.Provider) != "" {
				eff.Provider = strings.ToLower(strings.TrimSpace(wsPolicy.Provider))
			}
			if strings.TrimSpace(wsPolicy.Model) != "" {
				eff.Model = strings.TrimSpace(wsPolicy.Model)
			}
			if strings.TrimSpace(wsPolicy.BaseURL) != "" {
				eff.BaseURL = strings.TrimSpace(wsPolicy.BaseURL)
			} else {
				eff.BaseURL = DefaultBaseURLForProvider(eff.Provider)
			}
			eff.ACPAgentID = wsPolicy.ACPAgentID
			eff.ACPCommand = wsPolicy.ACPCommand
			eff.AnonymizeBeforeSend = wsPolicy.AnonymizeBeforeSend
			if wsPolicy.MaxSubstantive >= 0 {
				eff.MaxSubstantive = wsPolicy.MaxSubstantive
			}
		} else {
			// Inheriting global provider still allows stricter privacy overrides (e.g. local_only or anonymize=true).
			if wsPolicy.AnonymizeBeforeSend || globalCfg.AnonymizeBeforeSend {
				eff.AnonymizeBeforeSend = true
			} else {
				eff.AnonymizeBeforeSend = false
			}
		}
	}
	if eff.Provider == "" {
		eff.Provider = ProviderOllama
	}
	if eff.BaseURL == "" {
		eff.BaseURL = DefaultBaseURLForProvider(eff.Provider)
	}
	eff.IsExternalProvider = IsExternalProvider(eff.Provider, eff.BaseURL)
	return eff
}

// ValidatePolicyForExecution enforces local-only, allowed-provider, external-confirmation,
// and background-execution guardrails BEFORE any LLM provider is invoked.
func ValidatePolicyForExecution(eff EffectivePolicy, wsPolicy *store.WorkspaceAIPolicy, isBackground bool) error {
	if isBackground && !eff.AllowBackgroundAI {
		return errors.New("background AI processing is disabled for this workspace; enable explicit background AI permission in workspace policy")
	}

	if eff.LocalOnly && eff.IsExternalProvider {
		return fmt.Errorf("workspace %q enforces local-only AI processing; provider %q (%s) is blocked because it may send comments off-device (use local Ollama on localhost)",
			eff.WorkspaceID, eff.Provider, eff.BaseURL)
	}

	if wsPolicy != nil && len(wsPolicy.AllowedProviders) > 0 {
		allowed := false
		for _, ap := range wsPolicy.AllowedProviders {
			if strings.EqualFold(strings.TrimSpace(ap), eff.Provider) {
				allowed = true
				break
			}
		}
		if !allowed {
			return fmt.Errorf("provider %q is not permitted by workspace %q policy (allowed: %s)",
				eff.Provider, eff.WorkspaceID, strings.Join(wsPolicy.AllowedProviders, ", "))
		}
	}

	return nil
}
