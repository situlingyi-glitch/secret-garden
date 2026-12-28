// Package playback 是播放模块的骨架实现。
package playback

import (
	"context"

	"github.com/secret-garden/secret-garden/internal/modules/playback/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// New 返回 api.Service 的占位实现。
func New() api.Service { return &service{} }

type service struct{}

func (s *service) IssuePlayToken(ctx context.Context, in api.IssuePlayTokenInput) (*api.PlayToken, error) {
	return nil, apperr.NotImplemented("playback.IssuePlayToken")
}

func (s *service) ReportProgress(ctx context.Context, in api.ProgressInput) error {
	return apperr.NotImplemented("playback.ReportProgress")
}
