package relay

import (
	relaycommon "github.com/0uiYu/api-project/relay/common"
	"github.com/0uiYu/api-project/relaykit/types"
)

func yuanOneErrorFromParamOverride(err error) *types.YuanOneError {
	if fixedErr, ok := relaycommon.AsParamOverrideReturnError(err); ok {
		return relaycommon.YuanOneErrorFromParamOverride(fixedErr)
	}
	return types.NewError(err, types.ErrorCodeChannelParamOverrideInvalid, types.ErrOptionWithSkipRetry())
}
