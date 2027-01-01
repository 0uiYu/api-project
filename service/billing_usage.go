package service

import (
	"github.com/0uiYu/api-project/model"
	relaycommon "github.com/0uiYu/api-project/relay/common"
	"github.com/0uiYu/api-project/relaykit/dto"
)

const (
	usageBillingPathLocal              = "local"
	usageBillingPathUpstream           = "upstream"
	usageBillingPathOpenAI             = "billing-usage-openai"
	usageBillingPathOpenAIEstimated    = "billing-usage-openai-estimated"
	usageBillingPathAnthropic          = "billing-usage-anthropic"
	usageBillingPathAnthropicEstimated = "billing-usage-anthropic-estimated"
	usageBillingPathGemini             = "billing-usage-gemini"
	usageBillingPathGeminiEstimated    = "billing-usage-gemini-estimated"
)

// A response can have valid input counts but no final output count.
func textUsageSource(info *relaycommon.RelayInfo, raw *dto.Usage, local bool) string {
	if raw == nil {
		return "MISSING"
	}
	if raw.BillingUsage != nil && raw.BillingUsage.Estimated {
		return "ESTIMATED"
	}
	if info.UsageFrameExpected && !info.UsageFrameReceived {
		if local {
			return "ESTIMATED"
		}
		return "MISSING"
	}
	if local && !info.UsageFrameReceived {
		return "ESTIMATED"
	}
	u := effectiveBillingUsage(raw)
	if u == nil || u.PromptTokens < 0 || u.CompletionTokens < 0 || u.PromptTokensDetails.CachedTokens < 0 {
		return "MISSING"
	}
	if u.PromptTokens == 0 && u.CompletionTokens == 0 && u.PromptTokensDetails.CachedTokens == 0 {
		return "MISSING"
	}
	if info.IsStream && info.StreamStatus != nil && !info.UsageFrameReceived && !info.StreamStatus.IsNormalEnd() && raw.BillingUsage == nil {
		return "MISSING"
	}
	return "ACTUAL"
}

func effectiveBillingUsage(usage *dto.Usage) *dto.Usage {
	if billingUsage, ok := usageFromBillingUsage(usage); ok {
		return billingUsage
	}
	return usage
}

func usageBillingPathForLog(isLocalCountTokens bool, usage *dto.Usage) string {
	effectiveUsage, ok := usageFromBillingUsage(usage)
	if !ok {
		if isLocalCountTokens {
			return usageBillingPathLocal
		}
		return usageBillingPathUpstream
	}

	switch effectiveUsage.UsageSemantic {
	case dto.BillingUsageSemanticOpenAI:
		if usage.BillingUsage.Estimated {
			return usageBillingPathOpenAIEstimated
		}
		return usageBillingPathOpenAI
	case dto.BillingUsageSemanticAnthropic:
		if usage.BillingUsage.Estimated {
			return usageBillingPathAnthropicEstimated
		}
		return usageBillingPathAnthropic
	case dto.BillingUsageSemanticGemini:
		if usage.BillingUsage.Estimated {
			return usageBillingPathGeminiEstimated
		}
		return usageBillingPathGemini
	}

	return usageBillingPathUpstream
}

func appendUsageBillingPathForLog(other *model.LogOther, isLocalCountTokens bool, usage *dto.Usage) {
	if other == nil {
		return
	}
	other.SetAdmin("usage_billing_path", usageBillingPathForLog(isLocalCountTokens, usage))
}

func usageFromBillingUsage(usage *dto.Usage) (*dto.Usage, bool) {
	if usage == nil || usage.BillingUsage == nil {
		return nil, false
	}
	return usage.BillingUsage.CanonicalUsage()
}
