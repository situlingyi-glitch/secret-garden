// Package identity 是账号与认证模块的骨架实现。
// 当前所有方法均返回 NOT_IMPLEMENTED，仅用于固化接口边界与依赖注入点。
package identity

import (
	"context"

	"github.com/secret-garden/secret-garden/internal/modules/identity/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// New 返回 api.Service 的占位实现。
func New() api.Service { return &service{} }

type service struct{}

func (s *service) Register(ctx context.Context, in api.RegisterInput) (*api.Session, error) {
	return nil, apperr.NotImplemented("identity.Register")
}

func (s *service) Login(ctx context.Context, in api.LoginInput) (*api.Session, error) {
	return nil, apperr.NotImplemented("identity.Login")
}

func (s *service) IssueGuestToken(ctx context.Context, in api.GuestInput) (*api.GuestToken, error) {
	return nil, apperr.NotImplemented("identity.IssueGuestToken")
}
