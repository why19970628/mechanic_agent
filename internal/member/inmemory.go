package member

import (
	"context"
	"sync"
)

type InMemoryStore struct {
	mu   sync.Mutex
	data map[string]Record
}

func NewInMemoryStore() *InMemoryStore {
	return &InMemoryStore{
		data: make(map[string]Record),
	}
}

func (s *InMemoryStore) Get(_ context.Context, memberID string) (Record, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.data[memberID]
	return rec, ok, nil
}

func (s *InMemoryStore) PutIfAbsent(_ context.Context, rec Record) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, ok := s.data[rec.MemberID]
	if ok {
		return existing, nil
	}
	s.data[rec.MemberID] = rec
	return rec, nil
}

func (s *InMemoryStore) DecrementIfEnough(_ context.Context, memberID string, n int64) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.data[memberID]
	if !ok {
		return Record{}, ErrQuotaExhausted
	}
	if n <= 0 {
		return rec, nil
	}
	if rec.Quota < n {
		return rec, ErrQuotaExhausted
	}
	rec.Quota -= n
	s.data[memberID] = rec
	return rec, nil
}

func (s *InMemoryStore) Increment(_ context.Context, memberID string, n int64) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.data[memberID]
	if !ok {
		return Record{}, ErrQuotaExhausted
	}
	if n <= 0 {
		return rec, nil
	}
	rec.Quota += n
	s.data[memberID] = rec
	return rec, nil
}
