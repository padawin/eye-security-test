package api

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// A background task is a process running in the background at a regular
// interval. It can not be communicated to from the outside, unlike a worker
// which does things only on demand.

type BackgroundTaskCb func(ctx context.Context) error

type BackgroundTask struct {
	id       any
	logger   *slog.Logger
	wg       *sync.WaitGroup
	task     BackgroundTaskCb
	interval time.Duration
}

func NewBackgroundTask(wg *sync.WaitGroup, taskId any, task BackgroundTaskCb, interval time.Duration, logger *slog.Logger) *BackgroundTask {
	return &BackgroundTask{
		id:       taskId,
		logger:   logger,
		interval: interval,
		wg:       wg,
		task:     task,
	}
}

func (t *BackgroundTask) Run(ctx context.Context) {
	t.logger.Info("starting background task", "task", fmt.Sprintf("%T", t.id))
	t.wg.Add(1)

	go func() {
		defer t.wg.Done()

		defer func() {
			err := recover()
			if err != nil {
				t.logger.ErrorContext(ctx, "panic while running background task", "task", fmt.Sprintf("%T", t.id), "error", err)
			}
		}()

		err := t.runBackgroundTask(ctx)
		if err != nil {
			t.logger.ErrorContext(ctx, "error while running background task", "task", fmt.Sprintf("%T", t.id), "error", err)
		}
		t.logger.Info("background task finished", "task", fmt.Sprintf("%T", t.id))
	}()
}

func (t *BackgroundTask) runBackgroundTask(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			t.logger.Info("stop background task", "task", fmt.Sprintf("%T", t.id))
			return nil
		case <-time.After(t.interval):
			err := t.task(ctx)
			if err != nil {
				return err
			}
		}
	}
}
