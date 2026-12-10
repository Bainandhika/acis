package worker

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/Bainandhika/acis/backend/internal/infrastructure/metrics"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/notification"
)

type NotificationHandler func(ctx context.Context, job notification.NotificationJob) error

type WorkerPool struct {
	jobChan     chan notification.NotificationJob
	workerCount int
	handlers    map[string]NotificationHandler
	repo        notification.OutboxRepository
	wg          sync.WaitGroup
	stopChan    chan struct{}
	stopOnce    sync.Once
	mu          sync.RWMutex
}

func NewWorkerPool(repo notification.OutboxRepository, workerCount int, chanBufferSize int) *WorkerPool {
	if workerCount <= 0 {
		workerCount = 3
	}
	if chanBufferSize <= 0 {
		chanBufferSize = 100
	}
	return &WorkerPool{
		jobChan:     make(chan notification.NotificationJob, chanBufferSize),
		workerCount: workerCount,
		handlers:    make(map[string]NotificationHandler),
		repo:        repo,
		stopChan:    make(chan struct{}),
	}
}

func (p *WorkerPool) RegisterHandler(channel string, handler NotificationHandler) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.handlers[channel] = handler
}

func (p *WorkerPool) Submit(job notification.NotificationJob) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	select {
	case <-p.stopChan:
		return false
	default:
	}
	select {
	case p.jobChan <- job:
		return true
	default:
		return false
	}
}

func (p *WorkerPool) Start(ctx context.Context) {
	for i := 1; i <= p.workerCount; i++ {
		p.wg.Add(1)
		go p.worker(ctx, i)
	}
	slog.Info("Outbox worker pool started", slog.Int("workers", p.workerCount))
}

func (p *WorkerPool) worker(ctx context.Context, id int) {
	defer p.wg.Done()
	for {
		select {
		case <-p.stopChan:
			return
		case job, ok := <-p.jobChan:
			if !ok {
				return
			}
			p.processJob(ctx, job, id)
		}
	}
}

func (p *WorkerPool) processJob(ctx context.Context, job notification.NotificationJob, workerID int) {
	p.mu.RLock()
	handler, exists := p.handlers[job.Channel]
	p.mu.RUnlock()

	if !exists {
		errMsg := fmt.Sprintf("no handler registered for channel: %s", job.Channel)
		slog.Error(errMsg, slog.String("job_id", job.ID), slog.String("channel", job.Channel))
		metrics.OutboxFailedTotal.WithLabelValues(job.Channel).Inc()
		_ = p.repo.MarkFailed(ctx, job.ID, errMsg)
		return
	}

	if err := handler(ctx, job); err != nil {
		slog.Error("Failed to execute notification job",
			slog.Any("error", err),
			slog.String("job_id", job.ID),
			slog.String("channel", job.Channel),
			slog.Int("worker_id", workerID),
		)
		metrics.OutboxFailedTotal.WithLabelValues(job.Channel).Inc()
		_ = p.repo.MarkFailed(ctx, job.ID, err.Error())
		return
	}

	metrics.OutboxPublishedTotal.WithLabelValues(job.Channel).Inc()
	_ = p.repo.MarkSent(ctx, job.ID)
}

func (p *WorkerPool) Stop() {
	p.stopOnce.Do(func() {
		p.mu.Lock()
		close(p.stopChan)
		close(p.jobChan)
		p.mu.Unlock()
		p.wg.Wait()
		slog.Info("Outbox worker pool stopped gracefully")
	})
}
