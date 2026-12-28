// Package community 是社区模块的骨架实现。
package community

import (
	"context"

	"github.com/secret-garden/secret-garden/internal/modules/community/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// New 返回 api.Service 的占位实现。
func New() api.Service { return &service{} }

type service struct{}

func (s *service) GetProfile(ctx context.Context, in api.ProfileQuery) (*api.Profile, error) {
	return nil, apperr.NotImplemented("community.GetProfile")
}

func (s *service) CreatePost(ctx context.Context, in api.CreatePostInput) (*api.Post, error) {
	return nil, apperr.NotImplemented("community.CreatePost")
}

func (s *service) Feed(ctx context.Context, in api.FeedQuery) (*api.FeedPage, error) {
	return nil, apperr.NotImplemented("community.Feed")
}
