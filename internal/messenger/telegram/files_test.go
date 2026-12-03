package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type fakeFileHandler struct {
	got   []domain.IncomingFile
	taken bool
}

func (f *fakeFileHandler) OnFile(_ context.Context, messenger, from string, file domain.IncomingFile) (bool, error) {
	if messenger != Type || from != "42" {
		return false, errors.New("wrong sender " + messenger + " " + from)
	}
	f.got = append(f.got, file)
	return f.taken, nil
}

type fakeFiles map[string][]byte

func (f fakeFiles) Fetch(_ context.Context, id string, limit int64) ([]byte, error) {
	if int64(len(f[id])) > limit {
		return nil, domain.ErrFileTooBig
	}
	return f[id], nil
}

func fileUpdate(m gotgbot.Message) gotgbot.Update {
	chat, user := private(42, "uk")
	m.MessageId, m.Chat, m.From, m.Date = 7, chat, user, 1764244800
	return gotgbot.Update{UpdateId: 7, Message: &m}
}

// A private photo (its largest size) or document goes to the module waiting for files; nobody waiting: the help.
func TestPrivateFilesGoToTheModule(t *testing.T) {
	r := newRig(t)
	h := &fakeFileHandler{taken: true}
	r.bot.HandleFile(h)
	r.bot.HandleUpdate(ctx, fileUpdate(gotgbot.Message{Photo: []gotgbot.PhotoSize{
		{FileId: "small", Width: 90, Height: 60, FileSize: 900}, {FileId: "big", Width: 1280, Height: 853, FileSize: 120000},
		{FileId: "mid", Width: 320, Height: 213, FileSize: 9000}}}))
	r.bot.HandleUpdate(ctx, fileUpdate(gotgbot.Message{Document: &gotgbot.Document{FileId: "doc", FileName: "receipt.pdf",
		MimeType: "application/pdf", FileSize: 2048}, Caption: "a caption"}))
	if len(h.got) != 2 {
		t.Fatalf("got %+v", h.got)
	}
	if p := h.got[0]; p.ID != "big" || !p.Photo || p.Size != 120000 || p.MIME != "image/jpeg" {
		t.Errorf("photo = %+v", p)
	}
	if d := h.got[1]; d.ID != "doc" || d.Name != "receipt.pdf" || d.MIME != "application/pdf" || d.Size != 2048 || d.Photo {
		t.Errorf("document = %+v", d)
	}
	if n := len(r.api.messages()); n != 0 {
		t.Errorf("answered %d times", n)
	}
	h.taken = false
	r.bot.HandleUpdate(ctx, fileUpdate(gotgbot.Message{Document: &gotgbot.Document{FileId: "doc2"}}))
	if msgs := r.api.messages(); len(msgs) != 1 {
		t.Errorf("not taken: answers %+v", msgs)
	}
}

func TestFetchFile(t *testing.T) {
	r := newRig(t)
	if _, err := r.bot.FetchFile(ctx, "x", 10); err == nil {
		t.Error("fetched without a reader")
	}
	r.bot.SetFiles(fakeFiles{"a": []byte("12345"), "b": []byte("0123456789AB")})
	if data, err := r.bot.FetchFile(ctx, "a", 10); err != nil || string(data) != "12345" {
		t.Errorf("a = %q %v", data, err)
	}
	if _, err := r.bot.FetchFile(ctx, "b", 10); !errors.Is(err, domain.ErrFileTooBig) {
		t.Errorf("b = %v", err)
	}
}

// BotFiles asks getFile for the path, then downloads it, refusing what is over the limit.
func TestBotFilesDownload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bot123:abcd/getFile":
			body, _ := io.ReadAll(r.Body)
			id := "small"
			for _, x := range []string{"big", "lying"} {
				if strings.Contains(string(body), x) {
					id = x
				}
			}
			size := map[string]int{"small": 5, "big": 50, "lying": 5}[id]
			_, _ = fmt.Fprintf(w, `{"ok":true,"result":{"file_id":%q,"file_unique_id":"u","file_size":%d,"file_path":"docs/%s.pdf"}}`, id, size, id)
		case "/file/bot123:abcd/docs/small.pdf":
			_, _ = w.Write([]byte("12345"))
		case "/file/bot123:abcd/docs/lying.pdf":
			_, _ = w.Write([]byte(strings.Repeat("x", 50)))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	b, err := gotgbot.NewBot("123:abcd", &gotgbot.BotOpts{DisableTokenCheck: true,
		BotClient: &gotgbot.BaseBotClient{DefaultRequestOpts: &gotgbot.RequestOpts{APIURL: srv.URL}}})
	if err != nil {
		t.Fatal(err)
	}
	f := BotFiles{Bot: b}
	if data, err := f.Fetch(ctx, "small", 10); err != nil || string(data) != "12345" {
		t.Errorf("small = %q %v", data, err)
	}
	if _, err := f.Fetch(ctx, "big", 10); !errors.Is(err, domain.ErrFileTooBig) {
		t.Errorf("big = %v", err)
	}
	if _, err := f.Fetch(ctx, "lying", 10); !errors.Is(err, domain.ErrFileTooBig) {
		t.Errorf("lying = %v", err)
	}
}
