// Package api 定义 region（地区与配置）模块的对外契约。
// 国家差异只体现在本模块返回的配置里，不产生接口分叉。
package api

import (
	"context"
	"time"
)

// Service 是地区与配置模块的服务契约。
type Service interface {
	// GetRegion 返回国家档案：币种、税费、可用支付渠道、年龄策略。
	GetRegion(ctx context.Context, countryCode string) (*Region, error)
	// GetFXRates 返回当前汇率快照（USD 为基准）。
	GetFXRates(ctx context.Context, quote string) ([]FXRate, error)
}

// Region 国家档案（对应 country_region 表）。
type Region struct {
	CountryCode       string
	Currency          string
	TaxMode           string
	TaxRate           float64
	PaymentChannels   []string
	GuestFreeEpisodes int
	AgePolicy         map[string]any
}

// FXRate 汇率快照。
type FXRate struct {
	Base     string
	Quote    string
	Rate     float64
	RateDate time.Time
	Source   string
}
