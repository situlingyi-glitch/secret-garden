// Package api 定义 content（内容与版权）模块的对外契约。
package api

import "context"

// Service 是内容与版权模块的服务契约。
type Service interface {
	// ListDramas 按国家内容池分页返回剧集。
	ListDramas(ctx context.Context, in ListDramasInput) (*DramaPage, error)
	// GetDrama 返回剧详情（含分集锁定态与国家策略）。
	GetDrama(ctx context.Context, in GetDramaInput) (*Drama, error)
	// ListEpisodes 返回分集列表。
	ListEpisodes(ctx context.Context, dramaID string) ([]Episode, error)
}

// ListDramasInput 列表查询。
type ListDramasInput struct {
	CountryCode string
	Category    string
	Cursor      string
	Limit       int
}

// GetDramaInput 详情查询。
type GetDramaInput struct {
	DramaID     string
	CountryCode string
	ViewerID    string
}

// Drama 剧集。
type Drama struct {
	ID            string
	Slug          string
	Title         string
	TotalEpisodes int
	AgeRating     string
	Status        string
}

// Episode 分集。
type Episode struct {
	ID         string
	DramaID    string
	EpNo       int
	Title      string
	DurationMS int
	Status     string
}

// DramaPage 游标分页结果。
type DramaPage struct {
	Items      []Drama
	NextCursor string
	HasMore    bool
}
