// Package api 定义 playback（播放）模块的对外契约。
package api

import (
	"context"
	"time"
)

// Service 是播放模块的服务契约。
type Service interface {
	// IssuePlayToken 签发 5 分钟播放令牌（绑集 / 绑身份 / 绑 region，ADR-017）。
	IssuePlayToken(ctx context.Context, in IssuePlayTokenInput) (*PlayToken, error)
	// ReportProgress 幂等上报观看进度。
	ReportProgress(ctx context.Context, in ProgressInput) error
}

// 播放令牌 scope：免费额度分层（游客 / 注册 / 已解锁）。
const (
	ScopeGuestFree      = "guest_free"
	ScopeRegisteredFree = "registered_free"
	ScopeUnlocked       = "unlocked"
)

// IssuePlayTokenInput 令牌签发入参；Subject 形如 user:U1 或 guest:G9。
type IssuePlayTokenInput struct {
	EpisodeID     string
	Subject       string
	CountryCode   string
	Scope         string
	EntitlementID string
}

// PlayToken 播放令牌。JTI 进 playback_token 表留痕，Token 本体不落库。
type PlayToken struct {
	Token     string
	ExpiresAt time.Time
	JTI       string
	Scope     string
}

// Claims 是 playToken 的载荷（§6.3）：绑集 ep、绑身份 sub、绑 region。
type Claims struct {
	Subject       string
	EpisodeID     string
	Region        string
	Scope         string
	EntitlementID string
	JTI           string
	IssuedAt      time.Time
	ExpiresAt     time.Time
}

// ProgressInput 进度入参。
type ProgressInput struct {
	EpisodeID  string
	Subject    string
	PositionMS int
}
