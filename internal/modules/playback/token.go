package playback

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/secret-garden/secret-garden/internal/modules/playback/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// defaultTokenTTL 是 playToken 的有效期（§6.3：5 分钟短票据，不进事务、不落库、不做吊销）。
const defaultTokenTTL = 5 * time.Minute

type tokenHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

// tokenClaims 是 JWT 载荷的线上结构。
type tokenClaims struct {
	Subject       string `json:"sub"`
	EpisodeID     string `json:"ep"`
	Region        string `json:"region"`
	Scope         string `json:"scope"`
	EntitlementID string `json:"ent_id,omitempty"`
	IssuedAt      int64  `json:"iat"`
	ExpiresAt     int64  `json:"exp"`
	JTI           string `json:"jti"`
}

// SignToken 以 HS256 签发 playToken。
func SignToken(secret []byte, claims api.Claims) (string, error) {
	if len(secret) == 0 {
		return "", fmt.Errorf("playToken: 密钥未配置")
	}
	header, err := json.Marshal(tokenHeader{Alg: "HS256", Typ: "JWT"})
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(tokenClaims{
		Subject:       claims.Subject,
		EpisodeID:     claims.EpisodeID,
		Region:        claims.Region,
		Scope:         claims.Scope,
		EntitlementID: claims.EntitlementID,
		IssuedAt:      claims.IssuedAt.Unix(),
		ExpiresAt:     claims.ExpiresAt.Unix(),
		JTI:           claims.JTI,
	})
	if err != nil {
		return "", err
	}
	signingInput := encodeSegment(header) + "." + encodeSegment(payload)
	return signingInput + "." + encodeSegment(sign(secret, signingInput)), nil
}

// VerifyToken 校验签名与有效期，返回载荷。签名/格式错误与过期都不外泄细节。
func VerifyToken(secret []byte, token string, now time.Time) (*api.Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, apperr.Unauthorized("播放令牌无效")
	}
	expected := encodeSegment(sign(secret, parts[0]+"."+parts[1]))
	if !hmac.Equal([]byte(expected), []byte(parts[2])) {
		return nil, apperr.Unauthorized("播放令牌签名不匹配")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, apperr.Unauthorized("播放令牌载荷损坏")
	}
	var wire tokenClaims
	if err := json.Unmarshal(payload, &wire); err != nil {
		return nil, apperr.Unauthorized("播放令牌载荷损坏")
	}
	claims := api.Claims{
		Subject:       wire.Subject,
		EpisodeID:     wire.EpisodeID,
		Region:        wire.Region,
		Scope:         wire.Scope,
		EntitlementID: wire.EntitlementID,
		JTI:           wire.JTI,
		IssuedAt:      time.Unix(wire.IssuedAt, 0).UTC(),
		ExpiresAt:     time.Unix(wire.ExpiresAt, 0).UTC(),
	}
	if !claims.ExpiresAt.After(now) {
		return nil, apperr.Unauthorized("播放令牌已过期")
	}
	return &claims, nil
}

// CheckBinding 执行三元绑定断言（§6.3）：任一不符即 403。
func CheckBinding(claims *api.Claims, episodeID, subject, region string) error {
	if claims.EpisodeID != episodeID {
		return apperr.New(apperr.CodeTokenEpisodeMismatch, "播放令牌与请求集不一致")
	}
	if claims.Subject != subject {
		return apperr.New(apperr.CodeTokenIdentityMismatch, "播放令牌与当前身份不一致")
	}
	if claims.Region != region {
		return apperr.New(apperr.CodeTokenRegionMismatch, "播放令牌与落地区不一致")
	}
	return nil
}

func sign(secret []byte, signingInput string) []byte {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(signingInput))
	return mac.Sum(nil)
}

func encodeSegment(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}
