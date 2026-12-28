// Package api 定义 community（社区）模块的对外契约。
package api

import (
	"context"
	"time"
)

// Service 是社区模块的服务契约。
type Service interface {
	// GetProfile 个人主页头部与关系态。
	GetProfile(ctx context.Context, in ProfileQuery) (*Profile, error)
	// CreatePost 发布内容（五类帖统一入口）。
	CreatePost(ctx context.Context, in CreatePostInput) (*Post, error)
	// Feed 返回关注 / 推荐 / 话题三种流之一。
	Feed(ctx context.Context, in FeedQuery) (*FeedPage, error)
}

// ProfileQuery 主页查询。
type ProfileQuery struct {
	UserID   string
	ViewerID string
}

// Profile 主页聚合。
type Profile struct {
	UserID    string
	Nickname  string
	AvatarURL string
	Bio       string
	Followers int64
	Verified  bool
}

// CreatePostInput 发布入参。
type CreatePostInput struct {
	AuthorID       string
	Type           string
	Title          string
	Body           string
	Visibility     string
	Topics         []string
	IdempotencyKey string
}

// Post 帖子。
type Post struct {
	ID        string
	Type      string
	Status    string
	CreatedAt time.Time
}

// FeedQuery 流查询；Kind 取 following / recommend / topic。
type FeedQuery struct {
	Kind        string
	TopicSlug   string
	CountryCode string
	ViewerID    string
	Cursor      string
	Limit       int
}

// FeedPage 游标分页结果。
type FeedPage struct {
	Items      []Post
	NextCursor string
	HasMore    bool
}
