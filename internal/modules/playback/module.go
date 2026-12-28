// Package playback 负责播放令牌签发与观看进度。
//
// 令牌口径（ADR-017 / §6.3）：5 分钟 HS256 短票据，绑定集、身份与 region；
// 本体不落库，只在 playback_token 表登记 jti 与元数据用于审计与风控。
package playback

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/secret-garden/secret-garden/internal/modules/playback/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
	"github.com/secret-garden/secret-garden/internal/platform/id"
)

// Config 是播放模块依赖。
type Config struct {
	Pool   *pgxpool.Pool
	Secret string
	Now    func() time.Time
	TTL    time.Duration // 缺省 5 分钟
}

// New 构造播放模块。
func New(cfg Config) api.Service {
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	ttl := cfg.TTL
	if ttl <= 0 {
		ttl = defaultTokenTTL
	}
	return &service{pool: cfg.Pool, secret: []byte(cfg.Secret), now: now, ttl: ttl}
}

type service struct {
	pool   *pgxpool.Pool
	secret []byte
	now    func() time.Time
	ttl    time.Duration
}

// IssuePlayToken 签发令牌并登记 jti。签发失败不回滚业务（§4.6 关键取舍）。
func (s *service) IssuePlayToken(ctx context.Context, in api.IssuePlayTokenInput) (*api.PlayToken, error) {
	if in.EpisodeID == "" || in.Subject == "" || in.CountryCode == "" {
		return nil, apperr.Invalid("签发播放令牌需要 episode_id、subject 与 country_code")
	}
	scope := in.Scope
	if scope == "" {
		scope = api.ScopeUnlocked
	}
	now := s.now().UTC()
	claims := api.Claims{
		Subject:       in.Subject,
		EpisodeID:     in.EpisodeID,
		Region:        in.CountryCode,
		Scope:         scope,
		EntitlementID: in.EntitlementID,
		JTI:           id.NewJTI(),
		IssuedAt:      now,
		ExpiresAt:     now.Add(s.ttl),
	}
	token, err := SignToken(s.secret, claims)
	if err != nil {
		return nil, apperr.Internal(err)
	}

	if s.pool != nil {
		var entID any
		if in.EntitlementID != "" {
			entID = in.EntitlementID
		}
		if _, err := s.pool.Exec(ctx, `INSERT INTO playback_token
				(jti, subject, episode_id, region, scope, ent_id, issued_at, expires_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			claims.JTI, claims.Subject, claims.EpisodeID, claims.Region, claims.Scope,
			entID, claims.IssuedAt, claims.ExpiresAt); err != nil {
			return nil, apperr.Internal(err)
		}
	}

	return &api.PlayToken{Token: token, ExpiresAt: claims.ExpiresAt, JTI: claims.JTI, Scope: claims.Scope}, nil
}

// ReportProgress 骨架阶段未实现（不属于 CP-1）。
func (s *service) ReportProgress(ctx context.Context, in api.ProgressInput) error {
	return apperr.NotImplemented("playback.ReportProgress")
}
