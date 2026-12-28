// Package api 定义 admin（管理后台）模块的对外契约。
// admin 只负责权限判定、审计与受控写，业务读写委托给各模块。
package api

import "context"

// Service 是后台模块的服务契约。
type Service interface {
	// CheckPermission 校验后台权限码（如 drama:pricing）。
	CheckPermission(ctx context.Context, in PermissionQuery) error
	// PreviewSettlement 结算预览：当期与冲减两笔金额不合并成净额。
	PreviewSettlement(ctx context.Context, in SettlementQuery) (*SettlementPreview, error)
}

// PermissionQuery 权限校验入参。
type PermissionQuery struct {
	AdminID    string
	Permission string
}

// SettlementQuery 结算预览查询。
type SettlementQuery struct {
	ContractID  string
	CountryCode string
	Period      string
}

// SettlementPreview 结算预览；PayableUSD = CurrentAmountUSD + CarryAdjustmentUSD。
type SettlementPreview struct {
	CurrentAmountUSD   float64
	CarryAdjustmentUSD float64
	PayableUSD         float64
}
