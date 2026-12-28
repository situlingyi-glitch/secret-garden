// Package api 定义 moderation（审核风控）模块的对外契约。
package api

import (
	"context"
	"time"
)

// Service 是审核风控模块的服务契约。
type Service interface {
	// SubmitReport 提交举报，返回工单号与 SLA。
	SubmitReport(ctx context.Context, in ReportInput) (*ReportTicket, error)
	// OpenCase 创建审核案件（机审命中 / 举报转案件）。
	OpenCase(ctx context.Context, in CaseInput) (*Case, error)
}

// ReportInput 举报入参。
type ReportInput struct {
	ReporterID  string
	TargetType  string
	TargetID    string
	Reason      string
	Detail      string
	CountryCode string
}

// ReportTicket 举报工单。
type ReportTicket struct {
	TicketNo string
	Status   string
	SLADueAt time.Time
}

// CaseInput 案件来源；Source 取 publish / machine_hit / report / spot_check / appeal。
type CaseInput struct {
	Source      string
	TargetType  string
	TargetID    string
	CountryCode string
}

// Case 审核案件。
type Case struct {
	CaseNo string
	Queue  string
	Status string
}
