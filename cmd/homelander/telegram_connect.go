package main

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/messenger/telegram"
)

// telegramConnectWaits are the pauses between attempts to reach Telegram at start: about two
// minutes in all. A network blip (a reset connection, a timeout) on a redeploy then delays the
// start instead of failing it and sending the platform into a restart loop.
var telegramConnectWaits = []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 15 * time.Second, 30 * time.Second, 30 * time.Second, 30 * time.Second}

// connectTelegram builds the Telegram client, trying again while Telegram can't be reached. An
// answer from Telegram itself (a wrong or revoked token) is final: waiting won't fix it.
func connectTelegram(ctx context.Context, newAPI func(token string) (telegram.API, error), token string, log *slog.Logger, waits []time.Duration) (telegram.API, error) {
	for attempt := 0; ; attempt++ {
		api, err := newAPI(token)
		if err == nil {
			if attempt > 0 {
				log.Info("telegram reachable", "attempts", attempt+1)
			}
			return api, nil
		}
		var tgErr *gotgbot.TelegramError
		if errors.As(err, &tgErr) || attempt >= len(waits) {
			return nil, err
		}
		log.Warn("telegram unreachable, trying again", "err", err, "in", waits[attempt])
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(waits[attempt]):
		}
	}
}
