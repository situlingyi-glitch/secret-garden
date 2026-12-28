// Package messaging 是消息模块的骨架实现。
package messaging

import (
	"context"

	"github.com/secret-garden/secret-garden/internal/modules/messaging/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// New 返回 api.Service 的占位实现。
func New() api.Service { return &service{} }

type service struct{}

func (s *service) ListNotifications(ctx context.Context, in api.NotificationQuery) (*api.NotificationPage, error) {
	return nil, apperr.NotImplemented("messaging.ListNotifications")
}

func (s *service) SendDirectMessage(ctx context.Context, in api.SendMessageInput) (*api.Message, error) {
	return nil, apperr.NotImplemented("messaging.SendDirectMessage")
}
