package telegram

import (
	"errors"
	"testing"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestSendPhotoCaptionAndButton(t *testing.T) {
	r := newRig(t)
	m := domain.OutMessage{Text: "📊 Cameras?\nTurnout 64%", Image: &domain.OutImage{Data: []byte("PNG"), ContentType: "image/png"},
		Keyboard: [][]domain.LinkButton{{{Text: "Open the poll", URL: "https://t.me/b?start=poll_1"}}}}
	if _, err := r.bot.Send(ctx, domain.Destination{ChatID: "-1001000000001", ThreadID: "7"}, m); err != nil {
		t.Fatal(err)
	}
	ph := r.api.photos[0]
	kb, ok := ph.opts.ReplyMarkup.(gotgbot.InlineKeyboardMarkup)
	if ph.name != "photo.png" || string(ph.data) != "PNG" || ph.opts.Caption != m.Text || ph.opts.ParseMode != "" || ph.opts.MessageThreadId != 7 ||
		!ok || len(kb.InlineKeyboard) != 1 || kb.InlineKeyboard[0][0].Url != "https://t.me/b?start=poll_1" {
		t.Fatalf("photo = %+v", ph)
	}
}

func TestEditMedia(t *testing.T) {
	r := newRig(t)
	m := domain.OutMessage{Text: "new caption", Image: &domain.OutImage{Data: []byte("PNG2"), ContentType: "image/png"},
		Keyboard: [][]domain.LinkButton{{{Text: "Open", URL: "https://t.me/b?start=home"}}}}
	if err := r.bot.EditMedia(ctx, domain.Destination{ChatID: "-1001000000001"}, "55", m); err != nil {
		t.Fatal(err)
	}
	e := r.api.mediaEdits[0]
	if e.opts.ChatId != -1001000000001 || e.opts.MessageId != 55 || e.media.Caption != "new caption" || string(e.data) != "PNG2" ||
		len(e.opts.ReplyMarkup.InlineKeyboard) != 1 || e.opts.ReplyMarkup.InlineKeyboard[0][0].Url != "https://t.me/b?start=home" {
		t.Fatalf("media edit = %+v", e)
	}
	r.api.mod.editErr = &gotgbot.TelegramError{Code: 400, Description: "Bad Request: message is not modified"}
	if err := r.bot.EditMedia(ctx, domain.Destination{ChatID: "5"}, "6", m); err != nil {
		t.Fatalf("not modified = %v", err)
	}
	for _, desc := range []string{"Bad Request: message to edit not found", "Bad Request: message can't be edited"} {
		r.api.mod.editErr = &gotgbot.TelegramError{Code: 400, Description: desc}
		err := r.bot.EditMedia(ctx, domain.Destination{ChatID: "5"}, "6", m)
		var se *domain.SendError
		if !errors.As(err, &se) || se.Kind != domain.SendPermanent {
			t.Fatalf("%s = %v", desc, err)
		}
	}
	r.api.mod.editErr = &gotgbot.TelegramError{Code: 403, Description: "Forbidden: bot was kicked from the supergroup chat"}
	var se *domain.SendError
	if err := r.bot.EditMedia(ctx, domain.Destination{ChatID: "5"}, "6", m); !errors.As(err, &se) || se.Kind != domain.SendChatGone {
		t.Fatalf("kicked = %v", err)
	}
	r.api.mod.editErr = nil
	if err := r.bot.Pin(ctx, domain.Destination{ChatID: "-1001000000001"}, "55"); err != nil {
		t.Fatal(err)
	}
	if p := r.api.pinned(); len(p) != 1 || p[0].messageID != 55 || !p[0].opts.DisableNotification {
		t.Fatalf("pins = %+v", p)
	}
}
