// Package api 定义 identity（账号与认证）模块对外暴露的接口与 DTO。
// 边界规则：其他模块只允许 import 本包，禁止 import identity 的实现包与仓储。
package api

import (
	"context"
	"time"
)

// Service 是账号与认证模块的服务契约。
type Service interface {
	// Register 邮箱注册（验证码 + 密码 + 人机验证）。
	Register(ctx context.Context, in RegisterInput) (*Session, error)
	// Login 账号密码登录。
	Login(ctx context.Context, in LoginInput) (*Session, error)
	// IssueGuestToken 签发或续期游客令牌（24h，绑设备指纹与国家）。
	IssueGuestToken(ctx context.Context, in GuestInput) (*GuestToken, error)
}

// RegisterInput 注册入参。
type RegisterInput struct {
	Email        string
	Password     string
	VerifyCode   string
	CaptchaToken string
	CountryCode  string
}

// LoginInput 登录入参。
type LoginInput struct {
	Account     string
	Password    string
	CountryCode string
}

// GuestInput 游客令牌入参。
type GuestInput struct {
	DeviceFingerprint string
	CountryCode       string
}

// Session 登录会话（access token 15 分钟，refresh 走 httpOnly Cookie）。
type Session struct {
	UserID       string
	AccessToken  string
	RefreshToken string
	ExpiresAt    time.Time
}

// GuestToken 游客令牌。
type GuestToken struct {
	GuestID   string
	Token     string
	ExpiresAt time.Time
}
