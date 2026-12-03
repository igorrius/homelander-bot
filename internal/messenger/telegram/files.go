package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Files reads the files people send the bot: at most limit bytes, domain.ErrFileTooBig beyond.
type Files interface {
	Fetch(ctx context.Context, fileID string, limit int64) ([]byte, error)
}

// BotFiles reads files through the Bot API: getFile, then the file's download address.
type BotFiles struct {
	Bot    *gotgbot.Bot
	Client *http.Client // nil: http.DefaultClient
}

// Fetch downloads a file someone sent the bot.
func (f BotFiles) Fetch(ctx context.Context, fileID string, limit int64) ([]byte, error) {
	file, err := f.Bot.GetFileWithContext(ctx, fileID, &gotgbot.GetFileOpts{RequestOpts: &gotgbot.RequestOpts{Timeout: SendTimeout}})
	if err != nil {
		return nil, err
	}
	if file.FileSize > limit {
		return nil, domain.ErrFileTooBig
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, file.URL(f.Bot, nil), nil)
	if err != nil {
		return nil, err
	}
	client := f.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		// The address holds the bot's token: never pass it on in an error.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("telegram file download: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("telegram file download: status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, domain.ErrFileTooBig
	}
	return data, nil
}

// SetFiles gives the bot the way to read files people send it. Set it before the bot runs.
func (b *Bot) SetFiles(f Files) { b.files = f }

// HandleFile offers private photos and documents to h (a dialog waiting for files).
func (b *Bot) HandleFile(h domain.FileHandler) { b.fileHandlers = append(b.fileHandlers, h) }

var _ domain.FileFetcher = (*Bot)(nil)

// FetchFile reads a file someone sent the bot.
func (b *Bot) FetchFile(ctx context.Context, fileID string, limit int64) ([]byte, error) {
	if b.files == nil {
		return nil, errors.New("telegram: no file reader")
	}
	return b.files.Fetch(ctx, fileID, limit)
}

// incomingFile is the photo (its largest size) or document of a private message; false when it has none.
func incomingFile(m *gotgbot.Message) (domain.IncomingFile, bool) {
	switch {
	case len(m.Photo) > 0:
		best := m.Photo[0]
		for _, p := range m.Photo[1:] {
			if p.Width*p.Height > best.Width*best.Height {
				best = p
			}
		}
		return domain.IncomingFile{ID: best.FileId, MIME: "image/jpeg", Size: best.FileSize, Photo: true}, true
	case m.Document != nil:
		d := m.Document
		return domain.IncomingFile{ID: d.FileId, Name: d.FileName, MIME: d.MimeType, Size: d.FileSize}, true
	}
	return domain.IncomingFile{}, false
}

// takePrivateFile offers a private photo or document to the modules waiting for one; true when one took it.
func (b *Bot) takePrivateFile(ctx context.Context, m *gotgbot.Message) bool {
	f, ok := incomingFile(m)
	if !ok {
		return false
	}
	for _, h := range b.fileHandlers {
		taken, err := h.OnFile(ctx, Type, strconv.FormatInt(m.From.Id, 10), f)
		if err != nil {
			b.log.Warn("telegram private file not handled", "err", err)
		}
		if taken {
			return true
		}
	}
	return false
}
