package member

import (
	"context"
	"errors"
)

var ErrQuotaExhausted = errors.New("member quota exhausted")

// Record 表示会员当前剩余可用查询次数（Quota）。
type Record struct {
	MemberID string
	Quota    int64
}

// Store 为会员次数存储抽象，可替换为 Redis/MySQL 等实现，支持原子扣减。
type Store interface {
	Get(ctx context.Context, memberID string) (Record, bool, error)
	PutIfAbsent(ctx context.Context, rec Record) (Record, error)
	DecrementIfEnough(ctx context.Context, memberID string, n int64) (Record, error)
	Increment(ctx context.Context, memberID string, n int64) (Record, error)
}
