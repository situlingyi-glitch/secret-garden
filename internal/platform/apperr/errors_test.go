package apperr

import (
	"errors"
	"fmt"
	"testing"
)

func TestNewUsesCodeStatus(t *testing.T) {
	err := New(CodeInsufficientCredit, "还差 20 积分")
	if err.Code != CodeInsufficientCredit || err.Status != 200 {
		t.Fatalf("业务码应返回 200，实际 code=%s status=%d", err.Code, err.Status)
	}
	if StatusOf(CodeValidation) != 400 || StatusOf(CodeRateLimited) != 429 || StatusOf(CodeConcurrent) != 409 {
		t.Fatal("码表与 API 约定不一致")
	}
	if StatusOf("SOME_NEW_BUSINESS_CODE") != 200 {
		t.Fatal("未登记的业务码应默认 200")
	}
}

func TestWithDataDoesNotMutate(t *testing.T) {
	base := NotImplemented("identity.Register")
	withData := base.WithData(map[string]int{"required": 50})
	if withData == base {
		t.Fatal("WithData 应返回副本")
	}
	if _, ok := base.Data.(map[string]string); !ok {
		t.Fatalf("原错误的 Data 被覆盖: %#v", base.Data)
	}
	if got, ok := withData.Data.(map[string]int); !ok || got["required"] != 50 {
		t.Fatalf("副本 Data 不正确: %#v", withData.Data)
	}
}

func TestAsAndWrap(t *testing.T) {
	cause := errors.New("dial tcp: connection refused")
	err := Internal(cause)
	if err.Error() == "" {
		t.Fatal("Error() 不应为空")
	}
	got, ok := As(fmt.Errorf("handler: %w", err))
	if !ok || got.Code != CodeInternal || got.Status != 500 {
		t.Fatalf("As 提取失败: %+v ok=%v", got, ok)
	}
	if !errors.Is(err, cause) {
		t.Fatal("Unwrap 应保留底层错误")
	}
}
