package domain

import (
	"context"
	"log/slog"
	"time"
)

// RunRequestDeadlines acts on requests' deadlines and on rules that wait (RunRules) once a minute until ctx is done.
func RunRequestDeadlines(ctx context.Context, s *RequestService, log *slog.Logger) {
	tk := time.NewTicker(time.Minute)
	defer tk.Stop()
	for {
		if _, err := s.RunDeadlines(ctx); err != nil && ctx.Err() == nil {
			log.Warn("request deadlines round failed", "err", err)
		}
		if _, err := s.RunRules(ctx); err != nil && ctx.Err() == nil {
			log.Warn("request rules round failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		}
	}
}
