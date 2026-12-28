// Package api 定义 messaging（消息）模块的对外契约。
package api

import (
	"context"
	"time"
)

// Service 是消息模块的服务契约。
type Service interface {
	// ListNotifications 通知中心分页。
	ListNotifications(ctx context.Context, in NotificationQuery) (*NotificationPage, error)
	// SendDirectMessage 发送私信（client_msg_id 幂等）。
	SendDirectMessage(ctx context.Context, in SendMessageInput) (*Message, error)
}

// NotificationQuery 通知查询。
type NotificationQuery struct {
	UserID string
	Cursor string
	Limit  int
}

// Notification 通知。
type Notification struct {
	ID        string
	Type      string
	Read      bool
	CreatedAt time.Time
}

// NotificationPage 游标分页结果。
type NotificationPage struct {
	Items      []Notification
	NextCursor string
	HasMore    bool
}

// SendMessageInput 发消息入参；Kind 取 text / image / post_card / drama_card。
type SendMessageInput struct {
	ConversationID string
	SenderID       string
	Kind           string
	Body           string
	ClientMsgID    string
}

// Message 私信消息。
type Message struct {
	ID             string
	ConversationID string
	Kind           string
	CreatedAt      time.Time
}
