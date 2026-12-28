// Package api 定义 ai（AI 创作）模块的对外契约。
package api

import "context"

// Service 是 AI 创作模块的服务契约。
type Service interface {
	// Estimate 试算积分消耗。
	Estimate(ctx context.Context, in EstimateInput) (*Estimate, error)
	// SubmitTask 提交生成任务（冻结积分 + 入队，幂等）。
	SubmitTask(ctx context.Context, in SubmitTaskInput) (*Task, error)
	// GetTask 查询任务状态。
	GetTask(ctx context.Context, taskNo string) (*Task, error)
}

// EstimateInput 试算入参。
type EstimateInput struct {
	Capability string
	ModelID    string
	Params     map[string]any
}

// Estimate 试算结果。
type Estimate struct {
	Credits int64
}

// SubmitTaskInput 提交入参。
type SubmitTaskInput struct {
	UserID         string
	Capability     string
	ModelID        string
	Prompt         string
	Params         map[string]any
	IdempotencyKey string
}

// Task 生成任务。
type Task struct {
	TaskNo        string
	Status        string
	CreditsHeld   int64
	QueuePosition int
	ETASeconds    int
}
