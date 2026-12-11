package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/messenger/telegram"
)

func TestConnectTelegramRetriesNetworkErrors(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	calls := 0
	api, err := connectTelegram(context.Background(), func(string) (telegram.API, error) {
		calls++
		if calls < 3 {
			return nil, errors.New("read: connection reset by peer")
		}
		return &fakeTelegram{}, nil
	}, "t", log, []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond})
	if err != nil || api == nil || calls != 3 {
		t.Fatalf("api=%v err=%v calls=%d, want a client after 3 calls", api, err, calls)
	}
}

func TestConnectTelegramGivesUpAfterTheWaits(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	calls := 0
	_, err := connectTelegram(context.Background(), func(string) (telegram.API, error) {
		calls++
		return nil, errors.New("timeout")
	}, "t", log, []time.Duration{time.Millisecond, time.Millisecond})
	if err == nil || calls != 3 {
		t.Fatalf("err=%v calls=%d, want an error after 3 calls", err, calls)
	}
}

func TestConnectTelegramStopsOnTelegramsAnswer(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	calls := 0
	_, err := connectTelegram(context.Background(), func(string) (telegram.API, error) {
		calls++
		return nil, &gotgbot.TelegramError{Code: 401, Description: "Unauthorized"}
	}, "t", log, []time.Duration{time.Millisecond, time.Millisecond})
	if err == nil || calls != 1 {
		t.Fatalf("err=%v calls=%d, want the token error at once", err, calls)
	}
}

func TestConnectTelegramStopsWhenShuttingDown(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls := 0
	_, err := connectTelegram(ctx, func(string) (telegram.API, error) {
		calls++
		return nil, errors.New("timeout")
	}, "t", log, []time.Duration{time.Hour})
	if err == nil || calls != 1 {
		t.Fatalf("err=%v calls=%d, want to stop at once", err, calls)
	}
}
