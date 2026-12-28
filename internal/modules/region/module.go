// Package region 是地区与配置模块的骨架实现。
package region

import (
	"context"

	"github.com/secret-garden/secret-garden/internal/modules/region/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// New 返回 api.Service 的占位实现。
func New() api.Service { return &service{} }

type service struct{}

func (s *service) GetRegion(ctx context.Context, countryCode string) (*api.Region, error) {
	return nil, apperr.NotImplemented("region.GetRegion")
}

func (s *service) GetFXRates(ctx context.Context, quote string) ([]api.FXRate, error) {
	return nil, apperr.NotImplemented("region.GetFXRates")
}
