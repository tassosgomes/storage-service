package scan

import (
	"context"
	"log/slog"
	"time"

	"github.com/tasso-gomes/storage-service/internal/domain"
)

const (
	pollInterval    = 5 * time.Second
	backoffInterval = 30 * time.Second
)

// jobClaimer can atomically claim the next pending scan job.
type jobClaimer interface {
	ClaimNextPending(ctx context.Context) (*domain.ScanJob, error)
}

// Worker polls the scan job queue and dispatches jobs to a Service.
type Worker struct {
	claimer jobClaimer
	svc     *Service
	logger  *slog.Logger
}

// NewWorker creates a new Worker.
func NewWorker(claimer jobClaimer, svc *Service, logger *slog.Logger) *Worker {
	return &Worker{claimer: claimer, svc: svc, logger: logger}
}

// Run starts the polling loop and blocks until ctx is cancelled.
func (w *Worker) Run(ctx context.Context) {
	w.logger.Info("scan worker started")
	for {
		job, err := w.claimer.ClaimNextPending(ctx)
		if err != nil {
			// Transient DB error: back off before retrying.
			w.logger.Error("scan worker: failed to claim job", slog.String("error", err.Error()))
			select {
			case <-ctx.Done():
				w.logger.Info("scan worker stopped")
				return
			case <-time.After(backoffInterval):
				continue
			}
		}

		if job == nil {
			// Queue empty: wait before next poll.
			select {
			case <-ctx.Done():
				w.logger.Info("scan worker stopped")
				return
			case <-time.After(pollInterval):
				continue
			}
		}

		w.logger.Info("scan worker: processing job",
			slog.String("job_id", job.ID),
			slog.String("file_id", job.FileID),
			slog.Int("attempts", job.Attempts))
		w.svc.ProcessJob(ctx, job)
	}
}
