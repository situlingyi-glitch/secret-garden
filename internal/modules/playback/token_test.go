package playback

import (
	"context"
	"testing"
	"time"

	"github.com/secret-garden/secret-garden/internal/modules/playback/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// TestPlayTokenIssueAndVerify 覆盖 ADR-017 的令牌口径：5 分钟有效、三元绑定、不落库。
func TestPlayTokenIssueAndVerify(t *testing.T) {
	now := time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC)
	secret := "test-secret"
	svc := New(Config{Secret: secret, Now: func() time.Time { return now }})

	token, err := svc.IssuePlayToken(context.Background(), api.IssuePlayTokenInput{
		EpisodeID:     "ep-11",
		Subject:       "user:u1",
		CountryCode:   "US",
		Scope:         api.ScopeUnlocked,
		EntitlementID: "ent-1",
	})
	if err != nil {
		t.Fatalf("签发失败: %v", err)
	}
	if token.Token == "" || token.JTI == "" {
		t.Fatalf("令牌与 jti 不能为空: %+v", token)
	}
	if !token.ExpiresAt.Equal(now.Add(5 * time.Minute)) {
		t.Fatalf("有效期期望 5 分钟，实际 %s", token.ExpiresAt)
	}

	claims, err := VerifyToken([]byte(secret), token.Token, now)
	if err != nil {
		t.Fatalf("验签失败: %v", err)
	}
	if claims.Subject != "user:u1" || claims.EpisodeID != "ep-11" || claims.Region != "US" ||
		claims.Scope != api.ScopeUnlocked || claims.EntitlementID != "ent-1" || claims.JTI != token.JTI {
		t.Fatalf("claims 不符合预期: %+v", claims)
	}
	if err := CheckBinding(claims, "ep-11", "user:u1", "US"); err != nil {
		t.Fatalf("三元绑定应通过: %v", err)
	}

	if _, err := VerifyToken([]byte(secret), token.Token, now.Add(6*time.Minute)); err == nil {
		t.Fatal("过期令牌必须验签失败")
	}
	if _, err := VerifyToken([]byte("other-secret"), token.Token, now); err == nil {
		t.Fatal("错误密钥必须验签失败")
	}

	// 重新签发必须是新 jti（幂等重放时"新签"的可观测证据）。
	again, err := svc.IssuePlayToken(context.Background(), api.IssuePlayTokenInput{
		EpisodeID: "ep-11", Subject: "user:u1", CountryCode: "US", Scope: api.ScopeUnlocked,
	})
	if err != nil {
		t.Fatalf("重新签发失败: %v", err)
	}
	if again.JTI == token.JTI {
		t.Fatal("重新签发应生成新的 jti")
	}
}

// TestCheckBindingRejectsMismatch 覆盖三类越权断言对应的错误码。
func TestCheckBindingRejectsMismatch(t *testing.T) {
	claims := &api.Claims{Subject: "user:u1", EpisodeID: "ep-11", Region: "US"}
	cases := []struct {
		ep, sub, region, code string
	}{
		{"ep-12", "user:u1", "US", apperr.CodeTokenEpisodeMismatch},
		{"ep-11", "user:u2", "US", apperr.CodeTokenIdentityMismatch},
		{"ep-11", "user:u1", "CN", apperr.CodeTokenRegionMismatch},
	}
	for _, tc := range cases {
		err := CheckBinding(claims, tc.ep, tc.sub, tc.region)
		appErr, ok := apperr.As(err)
		if !ok || appErr.Code != tc.code {
			t.Fatalf("期望 %s，实际 %v", tc.code, err)
		}
	}
}
