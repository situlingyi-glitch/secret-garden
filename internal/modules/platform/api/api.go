// Package api 定义 platform（基础能力）模块的对外契约。
// 注意：本模块对应架构中的第 12 个业务模块（i18n 词条、outbox、任务调度、
// 对象存储、可观测、幂等组件），与进程级基础设施包 internal/platform 不是一回事。
package api

import (
	"context"
	"time"
)

// Service 是基础能力模块的服务契约。
type Service interface {
	// Translate 读取词条（按 locale + namespace + key）。
	Translate(ctx context.Context, in TranslateInput) (string, error)
	// SaveIdempotentResponse 保存请求级幂等响应快照（24h）。
	SaveIdempotentResponse(ctx context.Context, in IdempotencyInput) error
}

// TranslateInput 词条查询。
type TranslateInput struct {
	Locale    string
	Namespace string
	Key       string
}

// IdempotencyInput 幂等快照。
type IdempotencyInput struct {
	Key      string
	Response []byte
	TTL      time.Duration
}
