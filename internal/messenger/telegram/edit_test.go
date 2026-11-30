package telegram

import (
	"errors"
	"testing"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestSendHTML(t *testing.T) {
	r := newRig(t)
	if _, err := r.bot.Send(ctx, domain.Destination{ChatID: "1000001"}, domain.OutMessage{Text: "<b>x</b>", HTML: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.bot.Send(ctx, domain.Destination{ChatID: "1000001"}, domain.OutMessage{Text: "<b>x</b>"}); err != nil {
		t.Fatal(err)
	}
	m := r.api.messages()
	if m[0].opts.ParseMode != "HTML" || m[1].opts.ParseMode != "" {
		t.Fatalf("parse modes = %q, %q", m[0].opts.ParseMode, m[1].opts.ParseMode)
	}
}

func TestSendKeyboardRows(t *testing.T) {
	r := newRig(t)
	kb := [][]domain.LinkButton{{{Text: "A", Data: "poll:t:1"}, {Text: "B", Data: "poll:t:2"}}, {{Text: "Done", Data: "poll:d:1"}}}
	if _, err := r.bot.Send(ctx, domain.Destination{ChatID: "1000001"}, domain.OutMessage{Text: "x", Keyboard: kb,
		Buttons: []domain.LinkButton{{Text: "ignored", URL: "https://x"}}}); err != nil {
		t.Fatal(err)
	}
	got, ok := r.api.messages()[0].opts.ReplyMarkup.(gotgbot.InlineKeyboardMarkup)
	if !ok || len(got.InlineKeyboard) != 2 || len(got.InlineKeyboard[0]) != 2 || got.InlineKeyboard[0][1].CallbackData != "poll:t:2" ||
		got.InlineKeyboard[1][0].Text != "Done" {
		t.Fatalf("markup = %#v", r.api.messages()[0].opts.ReplyMarkup)
	}
}

func TestEditMessage(t *testing.T) {
	r := newRig(t)
	m := domain.OutMessage{Text: "<b>Voted 3</b>", HTML: true, Keyboard: [][]domain.LinkButton{{{Text: "Vote", URL: "https://t.me/b?start=poll_1"}}}}
	if err := r.bot.Edit(ctx, domain.Destination{ChatID: "-1001000000001", ThreadID: "7"}, "55", m); err != nil {
		t.Fatal(err)
	}
	o := r.api.mod.editOpts[0]
	kb := o.ReplyMarkup
	if o.ChatId != -1001000000001 || o.MessageId != 55 || o.Text != m.Text || o.ParseMode != "HTML" || len(kb.InlineKeyboard) != 1 ||
		kb.InlineKeyboard[0][0].Url != "https://t.me/b?start=poll_1" {
		t.Fatalf("edit = %+v", o)
	}
	if err := r.bot.Edit(ctx, domain.Destination{ChatID: "5"}, "6", domain.OutMessage{Text: "no buttons"}); err != nil {
		t.Fatal(err)
	}
	if kb := r.api.mod.editOpts[1].ReplyMarkup; len(kb.InlineKeyboard) != 0 {
		t.Fatalf("buttons kept: %+v", kb)
	}
}

func TestEditMessageErrors(t *testing.T) {
	r := newRig(t)
	r.api.mod.editErr = &gotgbot.TelegramError{Code: 400, Description: "Bad Request: message is not modified"}
	if err := r.bot.Edit(ctx, domain.Destination{ChatID: "5"}, "6", domain.OutMessage{Text: "x"}); err != nil {
		t.Fatalf("not modified = %v", err)
	}
	r.api.mod.editErr = &gotgbot.TelegramError{Code: 400, Description: "Bad Request: message to edit not found"}
	err := r.bot.Edit(ctx, domain.Destination{ChatID: "5"}, "6", domain.OutMessage{Text: "x"})
	var se *domain.SendError
	if !errors.As(err, &se) || se.Kind != domain.SendPermanent {
		t.Fatalf("gone = %v", err)
	}
}
