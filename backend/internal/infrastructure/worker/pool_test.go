package worker_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Bainandhika/acis/backend/internal/events"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/notification"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/worker"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type MockOutboxRepository struct {
	mock.Mock
}

func (m *MockOutboxRepository) EnqueueTx(ctx context.Context, exec notification.DBExecutor, channel, recipient string, payload interface{}) error {
	args := m.Called(ctx, exec, channel, recipient, payload)
	return args.Error(0)
}

func (m *MockOutboxRepository) FetchAndLockPending(ctx context.Context, limit int) ([]notification.NotificationJob, error) {
	args := m.Called(ctx, limit)
	return args.Get(0).([]notification.NotificationJob), args.Error(0)
}

func (m *MockOutboxRepository) MarkSent(ctx context.Context, id string) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockOutboxRepository) MarkFailed(ctx context.Context, id string, errMsg string) error {
	args := m.Called(ctx, id, errMsg)
	return args.Error(0)
}

func (m *MockOutboxRepository) CleanupSentOlderThan(ctx context.Context, age time.Duration) (int64, error) {
	args := m.Called(ctx, age)
	return args.Get(0).(int64), args.Error(1)
}

func TestWorkerPool_SuccessJob(t *testing.T) {
	mockRepo := new(MockOutboxRepository)
	pool := worker.NewWorkerPool(mockRepo, 2, 10)

	var wg sync.WaitGroup
	wg.Add(1)

	mockRepo.On("MarkSent", mock.Anything, "job-1").Return(nil).Run(func(args mock.Arguments) {
		wg.Done()
	})

	pool.RegisterHandler(events.EventWalletLowBalance, func(ctx context.Context, job notification.NotificationJob) error {
		return nil
	})

	pool.Start(context.Background())

	job := notification.NotificationJob{
		ID:        "job-1",
		Channel:   events.EventWalletLowBalance,
		Recipient: "family-1",
	}

	assert.True(t, pool.Submit(job))

	wg.Wait()
	pool.Stop()
	mockRepo.AssertExpectations(t)
}

func TestWorkerPool_FailureJob(t *testing.T) {
	mockRepo := new(MockOutboxRepository)
	pool := worker.NewWorkerPool(mockRepo, 2, 10)

	var wg sync.WaitGroup
	wg.Add(1)

	mockRepo.On("MarkFailed", mock.Anything, "job-2", "send failed").Return(nil).Run(func(args mock.Arguments) {
		wg.Done()
	})

	pool.RegisterHandler(events.EventProposalApproved, func(ctx context.Context, job notification.NotificationJob) error {
		return errors.New("send failed")
	})

	pool.Start(context.Background())

	job := notification.NotificationJob{
		ID:        "job-2",
		Channel:   events.EventProposalApproved,
		Recipient: "family-1",
	}

	assert.True(t, pool.Submit(job))

	wg.Wait()
	pool.Stop()
	mockRepo.AssertExpectations(t)
}

func TestWorkerPool_MissingHandler(t *testing.T) {
	mockRepo := new(MockOutboxRepository)
	pool := worker.NewWorkerPool(mockRepo, 2, 10)

	var wg sync.WaitGroup
	wg.Add(1)

	mockRepo.On("MarkFailed", mock.Anything, "job-3", "no handler registered for channel: unknown_channel").Return(nil).Run(func(args mock.Arguments) {
		wg.Done()
	})

	pool.Start(context.Background())

	job := notification.NotificationJob{
		ID:        "job-3",
		Channel:   "unknown_channel",
		Recipient: "family-1",
	}

	assert.True(t, pool.Submit(job))

	wg.Wait()
	pool.Stop()
	mockRepo.AssertExpectations(t)
}
