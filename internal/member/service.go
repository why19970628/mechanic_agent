package member

import (
	"context"
)

// Service 提供会员次数的业务方法：初始化、查询、扣减、回滚。
type Service struct {
	store        Store
	defaultQuota int64
}

func NewService(store Store, defaultQuota int64) *Service {
	return &Service{
		store:        store,
		defaultQuota: defaultQuota,
	}
}

func (s *Service) Ensure(ctx context.Context, memberID string) (Record, error) {
	return s.store.PutIfAbsent(ctx, Record{MemberID: memberID, Quota: s.defaultQuota})
}

func (s *Service) Get(ctx context.Context, memberID string) (Record, bool, error) {
	return s.store.Get(ctx, memberID)
}

func (s *Service) Consume(ctx context.Context, memberID string, n int64) (Record, error) {
	return s.store.DecrementIfEnough(ctx, memberID, n)
}

// Refund 在失败场景回滚次数（例如：LLM/RAG 调用失败）。
func (s *Service) Refund(ctx context.Context, memberID string, n int64) (Record, error) {
	return s.store.Increment(ctx, memberID, n)
}
