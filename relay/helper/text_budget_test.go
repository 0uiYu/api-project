package helper

import (
	"io"
	"strings"
	"testing"

	relaycommon "github.com/0uiYu/api-project/relay/common"
	"github.com/0uiYu/api-project/relaykit/dto"
	"github.com/stretchr/testify/require"
)

func TestTextBudgetEnforcesFinalPayload(t *testing.T) {
	t.Setenv("TEXT_OUTPUT_DEFAULT", "100")
	t.Setenv("TEXT_OUTPUT_CEILING", "200")
	n := 2
	request := &dto.GeneralOpenAIRequest{N: &n}
	info := &relaycommon.RelayInfo{Request: request}
	require.NoError(t, PrepareTextBudget(info))
	require.Equal(t, 200, info.TextOutputLimit*info.TextCandidates)
	body, err := CheckTextBudget(info, strings.NewReader(`{"n":2}`))
	require.NoError(t, err)
	data, err := io.ReadAll(body)
	require.NoError(t, err)
	require.JSONEq(t, `{"n":2,"max_tokens":100}`, string(data))
	for _, payload := range []string{`{"max_tokens":101}`, `{"max_completion_tokens":101}`, `{"n":3}`, `{"best_of":3}`} {
		_, err = CheckTextBudget(info, strings.NewReader(payload))
		require.Error(t, err)
	}
	n = 3
	require.Error(t, PrepareTextBudget(info))
}
