package service

import (
	"errors"
	"net/http"
	"strings"

	"github.com/0uiYu/api-project/model"
	"github.com/0uiYu/api-project/relaykit/types"
)

func (s *BillingSession) beginReceipt(quota int) *types.NewAPIError {
	i := s.relayInfo
	entry := model.TextSettlement{RequestID: i.RequestId, UserID: i.UserId, TokenID: i.TokenId, ModelName: i.GetBillingModelName(), Reserved: quota}
	sub, err := entry.Begin(s.funding.Source() == BillingSourceSubscription)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrTokenHold):
			return types.NewErrorWithStatusCode(err, types.ErrorCodePreConsumeTokenQuotaFailed, http.StatusForbidden, types.ErrOptionWithSkipRetry(), types.ErrOptionWithNoRecordErrorLog())
		case errors.Is(err, model.ErrOutstanding), errors.Is(err, model.ErrWalletHold), strings.Contains(err.Error(), "no active subscription"), strings.Contains(err.Error(), "subscription quota insufficient"):
			return types.NewErrorWithStatusCode(err, types.ErrorCodeInsufficientUserQuota, http.StatusForbidden, types.ErrOptionWithSkipRetry(), types.ErrOptionWithNoRecordErrorLog())
		default:
			return types.NewError(err, types.ErrorCodeUpdateDataError, types.ErrOptionWithSkipRetry())
		}
	}
	if sub != nil {
		f := s.funding.(*SubscriptionFunding)
		f.subscriptionId = sub.UserSubscriptionId
		f.preConsumed = sub.PreConsumed
		f.AmountTotal = sub.AmountTotal
		f.AmountUsedAfter = sub.AmountUsedAfter
		if plan, err := model.GetSubscriptionPlanInfoByUserSubscriptionId(sub.UserSubscriptionId); err == nil && plan != nil {
			f.PlanId = plan.PlanId
			f.PlanTitle = plan.PlanTitle
		}
	}
	s.preConsumedQuota = quota
	s.tokenConsumed = quota
	s.ledger = true
	s.syncRelayInfo()
	return nil
}

func (s *BillingSession) commitReceipt(amount int, source string, entry *model.Log) error {
	s.mu.Lock()
	if s.settled || s.refunded {
		s.mu.Unlock()
		return nil
	}
	// Once handed off, recovery owns the hold even if a commit acknowledgement is lost.
	s.settled = true
	s.mu.Unlock()
	if err := model.StageTextSettlement(s.relayInfo.RequestId, amount, source, entry); err != nil {
		return err
	}
	if entry != nil && amount > 0 && (source == "ACTUAL" || source == "FIXED") {
		if s.relayInfo.BillingSource == BillingSourceSubscription {
			checkAndSendSubscriptionQuotaNotify(s.relayInfo)
		} else {
			checkAndSendQuotaNotify(s.relayInfo, amount-s.preConsumedQuota, s.preConsumedQuota)
		}
	}
	return nil
}
