// Package api 定义 playback（播放）模块的对外契约。
package api

import (
	"context"
	"time"
)

// Service 是播放模块的服务契约。
type Service interface {
	// IssuePlayToken 签发 5 分钟播放令牌（绑集 / 绑身份 / 绑 region）。
	IssuePlayToken(ctx context.Context, in IssuePlayTokenInput) (*PlayToken, error)
	// ReportProgress 幂等上报观看进度。
	ReportProgress(ctx context.Context, in ProgressInput) error
}

// IssuePlayTokenInput 令牌签发入参；Subject 形如 user:U1 或 guest:G9。
type IssuePlayTokenInput struct {
	EpisodeID   string
	Subject     string
	CountryCode string
}

// PlayToken 播放令牌。
type PlayToken struct {
	Token     string
	ExpiresAt time.Time
}

// ProgressInput 进度入参。
type ProgressInput struct {
	EpisodeID  string
	Subject    string
	PositionMS int
}
