// Package content 是内容与版权模块的骨架实现。
package content

import (
	"context"

	"github.com/secret-garden/secret-garden/internal/modules/content/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// New 返回 api.Service 的占位实现。
func New() api.Service { return &service{} }

type service struct{}

func (s *service) ListDramas(ctx context.Context, in api.ListDramasInput) (*api.DramaPage, error) {
	return nil, apperr.NotImplemented("content.ListDramas")
}

func (s *service) GetDrama(ctx context.Context, in api.GetDramaInput) (*api.Drama, error) {
	return nil, apperr.NotImplemented("content.GetDrama")
}

func (s *service) ListEpisodes(ctx context.Context, dramaID string) ([]api.Episode, error) {
	return nil, apperr.NotImplemented("content.ListEpisodes")
}
