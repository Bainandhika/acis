package worker

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/Bainandhika/acis/backend/internal/infrastructure/notification"
)

const defaultOutboxRetention = 7 * 24 * time.Hour

type OutboxPoller struct {
	repo      notification.OutboxRepository
	pool      *WorkerPool
	interval  time.Duration
	batchSize int
	notifyCh  chan struct{}
	stopChan  chan struct{}
	stopOnce  sync.Once
	ticker    *time.Ticker
	cleanup   *time.Ticker
}

func NewOutboxPoller(repo notification.OutboxRepository, pool *WorkerPool, interval time.Duration, batchSize int) *OutboxPoller {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	if batchSize <= 0 {
		batchSize = 20
	}
	return &OutboxPoller{
		repo:      repo,
		pool:      pool,
		interval:  interval,
		batchSize: batchSize,
		notifyCh:  make(chan struct{}, 1),
		stopChan:  make(chan struct{}),
	}
}

// Notify wakes the outbox poller immediately after a DB commit without blocking the caller.
func (p *OutboxPoller) Notify() {
	select {
	case p.notifyCh <- struct{}{}:
	default:
	}
}

func (p *OutboxPoller) Start(ctx context.Context) {
	p.ticker = time.NewTicker(p.interval)
	p.cleanup = time.NewTicker(1 * time.Hour)
	slog.Info("Outbox poller started",
		slog.Duration("fallback_interval", p.interval),
		slog.Int("batch_size", p.batchSize),
	)

	// Initial poll and retention cleanup on boot
	p.poll(ctx)
	p.runCleanup(ctx)

	go func() {
		for {
			select {
			case <-p.stopChan:
				return
			case <-ctx.Done():
				return
			case <-p.notifyCh:
				p.poll(ctx)
			case <-p.ticker.C:
				p.poll(ctx)
			case <-p.cleanup.C:
				p.runCleanup(ctx)
			}
		}
	}()
}

func (p *OutboxPoller) poll(ctx context.Context) {
	jobs, err := p.repo.FetchAndLockPending(ctx, p.batchSize)
	if err != nil {
		slog.Error("Outbox poller failed to fetch pending notifications", slog.Any("error", err))
		return
	}

	if len(jobs) == 0 {
		return
	}

	slog.Debug("Fetched pending outbox jobs", slog.Int("job_count", len(jobs)))

	for _, job := range jobs {
		if !p.pool.Submit(job) {
			slog.Warn("Worker pool channel full, job will be retried next tick", slog.String("job_id", job.ID))
		}
	}
}

func (p *OutboxPoller) runCleanup(ctx context.Context) {
	deleted, err := p.repo.CleanupSentOlderThan(ctx, defaultOutboxRetention)
	if err != nil {
		slog.Warn("Outbox retention cleanup failed", slog.Any("error", err))
		return
	}
	if deleted > 0 {
		slog.Info("Cleaned up expired sent outbox rows", slog.Int64("deleted", deleted))
	}
}

func (p *OutboxPoller) Stop() {
	p.stopOnce.Do(func() {
		if p.ticker != nil {
			p.ticker.Stop()
		}
		if p.cleanup != nil {
			p.cleanup.Stop()
		}
		close(p.stopChan)
		slog.Info("Outbox poller stopped")
	})
}
