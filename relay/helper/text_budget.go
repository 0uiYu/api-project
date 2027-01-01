package helper

import (
	"bytes"
	"fmt"
	"io"
	"strconv"

	"github.com/0uiYu/api-project/common"
	relaycommon "github.com/0uiYu/api-project/relay/common"
	"github.com/0uiYu/api-project/relaykit/dto"
	"github.com/0uiYu/api-project/relaykit/types"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func PrepareTextBudget(info *relaycommon.RelayInfo) error {
	ceiling := min(1000000, max(1, common.GetEnvOrDefault("TEXT_OUTPUT_CEILING", 65536)))
	fallback := uint(min(ceiling, max(1, common.GetEnvOrDefault("TEXT_OUTPUT_DEFAULT", 4096))))
	var limit **uint
	var count *int
	switch r := info.Request.(type) {
	case *dto.GeneralOpenAIRequest:
		limit, count = &r.MaxTokens, r.N
		if r.MaxCompletionTokens != nil {
			if r.MaxTokens != nil {
				return fmt.Errorf("specify only one output limit")
			}
			limit = &r.MaxCompletionTokens
		}
	case *dto.ClaudeRequest:
		limit = &r.MaxTokens
	case *dto.OpenAIResponsesRequest:
		limit = &r.MaxOutputTokens
	case *dto.GeminiChatRequest:
		limit, count = &r.GenerationConfig.MaxOutputTokens, r.GenerationConfig.CandidateCount
	default:
		return fmt.Errorf("unsupported text billing request %T", info.Request)
	}
	if *limit == nil {
		*limit = &fallback
	}
	n := 1
	if count != nil {
		n = *count
	}
	if n <= 0 || n > ceiling || **limit == 0 || **limit > uint(ceiling/n) {
		return fmt.Errorf("total maximum output must be between 1 and %d tokens", ceiling)
	}
	info.TextOutputLimit, info.TextCandidates = int(**limit), n
	return nil
}

// Validate the final JSON after conversion and channel overrides, including passthrough.
func CheckTextBudget(info *relaycommon.RelayInfo, body io.Reader) (io.Reader, error) {
	data, err := io.ReadAll(body)
	if err != nil {
		return nil, err
	}
	if !gjson.ValidBytes(data) || !gjson.ParseBytes(data).IsObject() {
		return nil, fmt.Errorf("expected JSON text request")
	}
	field := "max_tokens"
	switch info.GetFinalRequestRelayFormat() {
	case types.RelayFormatGemini:
		field = "generationConfig.maxOutputTokens"
	case types.RelayFormatOpenAIResponses:
		field = "max_output_tokens"
	case types.RelayFormatClaude:
	default:
		if gjson.GetBytes(data, "max_completion_tokens").Exists() {
			field = "max_completion_tokens"
		}
	}
	for _, name := range []string{"max_tokens", "max_completion_tokens", "max_output_tokens", "generationConfig.maxOutputTokens", "generationConfig.max_output_tokens", "generation_config.max_output_tokens", "n", "best_of", "generationConfig.candidateCount", "generationConfig.candidate_count", "generation_config.candidate_count"} {
		v := gjson.GetBytes(data, name)
		if !v.Exists() {
			continue
		}
		maximum := info.TextOutputLimit
		switch name {
		case "n", "best_of", "generationConfig.candidateCount", "generationConfig.candidate_count", "generation_config.candidate_count":
			maximum = info.TextCandidates
		}
		value, err := strconv.Atoi(v.Raw)
		if err != nil || value < 1 || value > maximum {
			return nil, fmt.Errorf("upstream %s exceeds or invalidates reserved budget", name)
		}
	}
	if !gjson.GetBytes(data, field).Exists() {
		data, err = sjson.SetBytes(data, field, info.TextOutputLimit)
		if err != nil {
			return nil, err
		}
	}
	return bytes.NewReader(data), nil
}
