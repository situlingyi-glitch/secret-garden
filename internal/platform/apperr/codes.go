package apperr

// 稳定机器码。前端按 code 分支，message 只用于展示。
// 命名与 API-OUTLINE v1.10 §13 保持一致；新增错误码必须同步到该文档。
const (
	CodeOK             = "OK"
	CodeNotImplemented = "NOT_IMPLEMENTED"
	CodeNotFound       = "NOT_FOUND"
	CodeNotReady       = "NOT_READY"
	CodeInternal       = "INTERNAL_ERROR"
	CodeUnauthorized   = "UNAUTHORIZED"
	CodeForbidden      = "FORBIDDEN"
	CodeValidation     = "VALIDATION_FAILED"
	CodeRateLimited    = "RATE_LIMITED"
	CodeConcurrent     = "CONCURRENT_CONFLICT"

	// 积分与解锁
	CodeInsufficientCredit      = "INSUFFICIENT_CREDIT"
	CodeAlreadyUnlocked         = "ALREADY_UNLOCKED"
	CodePriceChanged            = "PRICE_CHANGED"
	CodeNotAvailableInCountry   = "NOT_AVAILABLE_IN_COUNTRY"
	CodeUnlockDisabled          = "UNLOCK_DISABLED"
	CodeSeriesExtensionRequired = "SERIES_EXTENSION_REQUIRED"
	CodeExtensionRangeConflict  = "EXTENSION_RANGE_CONFLICT"

	// 播放令牌
	CodeTokenEpisodeMismatch  = "TOKEN_EPISODE_MISMATCH"
	CodeTokenRegionMismatch   = "TOKEN_REGION_MISMATCH"
	CodeTokenIdentityMismatch = "TOKEN_IDENTITY_MISMATCH"
	CodeLoginRequired         = "LOGIN_REQUIRED"
	CodeGuestTokenInvalid     = "GUEST_TOKEN_INVALID"
	CodeGuestDailyLimit       = "GUEST_DAILY_LIMIT"

	// 支付与退款
	CodePaymentChannelUnavailable  = "PAYMENT_CHANNEL_UNAVAILABLE"
	CodePaymentGateClosed          = "PAYMENT_GATE_CLOSED"
	CodePaymentChannelNotAvailable = "PAYMENT_CHANNEL_NOT_AVAILABLE"
	CodeChannelNotAllowedInRegion  = "CHANNEL_NOT_ALLOWED_IN_REGION"
	CodeRefundQuoteExpired         = "REFUND_QUOTE_EXPIRED"
	CodeRefundAmountExceeded       = "REFUND_AMOUNT_EXCEEDED"
	CodeNoRefundableLot            = "NO_REFUNDABLE_LOT"

	// AI 创作
	CodeTaskNotCancelable = "TASK_NOT_CANCELABLE"

	// 社区与内容
	CodeContentReviewing         = "CONTENT_REVIEWING"
	CodeContentRemoved           = "CONTENT_REMOVED"
	CodeRegionChangePending      = "REGION_CHANGE_PENDING"
	CodePostRateLimited          = "POST_RATE_LIMITED"
	CodeCommentRateLimited       = "COMMENT_RATE_LIMITED"
	CodeCommentDepthExceeded     = "COMMENT_DEPTH_EXCEEDED"
	CodeBlockedRelation          = "BLOCKED_RELATION"
	CodeAccountMuted             = "ACCOUNT_MUTED"
	CodeAccountBanned            = "ACCOUNT_BANNED"
	CodeUploadTooLarge           = "UPLOAD_TOO_LARGE"
	CodeUnsupportedCodec         = "UNSUPPORTED_CODEC"
	CodeUploadConcurrencyLimit   = "UPLOAD_CONCURRENCY_LIMIT"
	CodeUploadDailyQuotaExceeded = "UPLOAD_DAILY_QUOTA_EXCEEDED"
	CodeUploadNotReady           = "UPLOAD_NOT_READY"
	CodeMediaCountExceeded       = "MEDIA_COUNT_EXCEEDED"
	CodeTopicLimitExceeded       = "TOPIC_LIMIT_EXCEEDED"
	CodeAIDeclarationRequired    = "AI_DECLARATION_REQUIRED"

	// 私信
	CodeDMRequestLimit       = "DM_REQUEST_LIMIT"
	CodeDMRequestDailyLimit  = "DM_REQUEST_DAILY_LIMIT"
	CodeDMRateLimited        = "DM_RATE_LIMITED"
	CodeDMBlocked            = "DM_BLOCKED"
	CodeDMImageNotAllowed    = "DM_IMAGE_NOT_ALLOWED"
	CodeDMMinorRestricted    = "DM_MINOR_RESTRICTED"
	CodeDMConversationClosed = "DM_CONVERSATION_CLOSED"

	// 举报、申诉与审核
	CodeAppealWindowExpired    = "APPEAL_WINDOW_EXPIRED"
	CodeAppealAlreadySubmitted = "APPEAL_ALREADY_SUBMITTED"
	CodeCaseAlreadyDecided     = "CASE_ALREADY_DECIDED"
)

// httpStatus 是 code 到 HTTP 状态码的唯一映射。
// 口径：业务失败默认 200 + 业务码；参数 400、未登录 401、无权限 403、
// 并发 409、限流 429、未实现 501、服务端异常 500。
var httpStatus = map[string]int{
	CodeOK:             200,
	CodeNotImplemented: 501,
	CodeNotFound:       404,
	CodeNotReady:       503,
	CodeInternal:       500,
	CodeUnauthorized:   401,
	CodeForbidden:      403,
	CodeValidation:     400,
	CodeRateLimited:    429,
	CodeConcurrent:     409,

	CodeInsufficientCredit:      200,
	CodeAlreadyUnlocked:         200,
	CodePriceChanged:            200,
	CodeNotAvailableInCountry:   200,
	CodeUnlockDisabled:          200,
	CodeSeriesExtensionRequired: 200,
	CodeExtensionRangeConflict:  409,

	CodeTokenEpisodeMismatch:  403,
	CodeTokenRegionMismatch:   403,
	CodeTokenIdentityMismatch: 403,
	CodeLoginRequired:         401,
	CodeGuestTokenInvalid:     401,
	CodeGuestDailyLimit:       200,

	CodePaymentChannelUnavailable:  200,
	CodePaymentGateClosed:          200,
	CodePaymentChannelNotAvailable: 200,
	CodeChannelNotAllowedInRegion:  400,
	CodeRefundQuoteExpired:         200,
	CodeRefundAmountExceeded:       200,
	CodeNoRefundableLot:            200,

	CodeTaskNotCancelable: 200,

	CodeContentReviewing:         200,
	CodeContentRemoved:           200,
	CodeRegionChangePending:      200,
	CodePostRateLimited:          200,
	CodeCommentRateLimited:       200,
	CodeCommentDepthExceeded:     200,
	CodeBlockedRelation:          200,
	CodeAccountMuted:             200,
	CodeAccountBanned:            200,
	CodeUploadTooLarge:           400,
	CodeUnsupportedCodec:         400,
	CodeUploadConcurrencyLimit:   429,
	CodeUploadDailyQuotaExceeded: 200,
	CodeUploadNotReady:           200,
	CodeMediaCountExceeded:       400,
	CodeTopicLimitExceeded:       400,
	CodeAIDeclarationRequired:    400,

	CodeDMRequestLimit:       200,
	CodeDMRequestDailyLimit:  200,
	CodeDMRateLimited:        429,
	CodeDMBlocked:            200,
	CodeDMImageNotAllowed:    200,
	CodeDMMinorRestricted:    200,
	CodeDMConversationClosed: 200,

	CodeAppealWindowExpired:    200,
	CodeAppealAlreadySubmitted: 200,
	CodeCaseAlreadyDecided:     409,
}

// StatusOf 返回 code 对应的 HTTP 状态码；未登记的业务码按 200 处理，
// 避免前端因为新增错误码而误判为服务端异常。
func StatusOf(code string) int {
	if status, ok := httpStatus[code]; ok {
		return status
	}
	return 200
}
