// Package ai 是 AI 创作模块的骨架实现。
package ai

import (
	"context"

	"github.com/secret-garden/secret-garden/internal/modules/ai/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// New 返回 api.Service 的占位实现。
func New() api.Service { return &service{} }

type service struct{}

func (s *service) Estimate(ctx context.Context, in api.EstimateInput) (*api.Estimate, error) {
	return nil, apperr.NotImplemented("ai.Estimate")
}

func (s *service) SubmitTask(ctx context.Context, in api.SubmitTaskInput) (*api.Task, error) {
	return nil, apperr.NotImplemented("ai.SubmitTask")
}

func (s *service) GetTask(ctx context.Context, taskNo string) (*api.Task, error) {
	return nil, apperr.NotImplemented("ai.GetTask")
}
