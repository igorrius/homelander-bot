package domain_test

import (
	"context"
	"io"
	"strconv"
	"sync"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type sentMessage struct{ ChatID, Text string }

type sentFile struct {
	To            domain.Destination
	Name, Caption string
	Data          []byte
}

type sentTo struct {
	To  domain.Destination
	Msg domain.OutMessage
	ID  string // the message id Send returned
}

type edited struct {
	To        domain.Destination
	MessageID string
	Msg       domain.OutMessage
}

type unpinned struct {
	To        domain.Destination
	MessageID string
}

// fakeMessenger records what it is asked to send. sendErrs are returned by
// Send one per call, in order; nil entries and an empty queue mean success.
type fakeMessenger struct {
	mu       sync.Mutex
	sent     []sentMessage
	sends    []sentTo
	sendErrs []error
	// sentWarnings, when set, is returned by Send after recording a message
	// (a pin that failed after the send), one per call, in order.
	sentWarnings []error
	n            int // messages sent so far: the next id is n+1
	unpins       []unpinned
	unpinErrs    []error // returned by Unpin one per call, in order
	edits        []edited
	editErrs     []error // returned by Edit one per call, in order
	files        []sentFile
	left         []string
	leaveErr     error
}

var (
	_ domain.Messenger  = (*fakeMessenger)(nil)
	_ domain.FileSender = (*fakeMessenger)(nil)
)

// SendFile records the file; it takes errors from sendErrs like Send.
func (f *fakeMessenger) SendFile(_ context.Context, to domain.Destination, file domain.OutFile) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.sendErrs) > 0 {
		err := f.sendErrs[0]
		f.sendErrs = f.sendErrs[1:]
		if err != nil {
			return err
		}
	}
	data, err := io.ReadAll(file.Data)
	if err != nil {
		return err
	}
	f.files = append(f.files, sentFile{to, file.Name, file.Caption, data})
	return nil
}

func (f *fakeMessenger) sentFiles() []sentFile {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]sentFile(nil), f.files...)
}

func (f *fakeMessenger) Type() string   { return "telegram" }
func (f *fakeMessenger) BotURL() string { return "https://t.me/test_bot" }
func (f *fakeMessenger) SendText(_ context.Context, chatID, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, sentMessage{chatID, text})
	return nil
}

func (f *fakeMessenger) Send(_ context.Context, to domain.Destination, m domain.OutMessage) (domain.SentMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.sendErrs) > 0 {
		err := f.sendErrs[0]
		f.sendErrs = f.sendErrs[1:]
		if err != nil {
			return domain.SentMessage{}, err
		}
	}
	f.n++
	id := strconv.Itoa(f.n)
	f.sends = append(f.sends, sentTo{to, m, id})
	if len(f.sentWarnings) > 0 {
		err := f.sentWarnings[0]
		f.sentWarnings = f.sentWarnings[1:]
		return domain.SentMessage{ID: id}, err
	}
	return domain.SentMessage{ID: id}, nil
}

// Unpin records the unpin; it takes errors from unpinErrs.
func (f *fakeMessenger) Unpin(_ context.Context, to domain.Destination, messageID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.unpinErrs) > 0 {
		err := f.unpinErrs[0]
		f.unpinErrs = f.unpinErrs[1:]
		if err != nil {
			return err
		}
	}
	f.unpins = append(f.unpins, unpinned{to, messageID})
	return nil
}

// Edit records the edit; it takes errors from editErrs.
func (f *fakeMessenger) Edit(_ context.Context, to domain.Destination, messageID string, m domain.OutMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.editErrs) > 0 {
		err := f.editErrs[0]
		f.editErrs = f.editErrs[1:]
		if err != nil {
			return err
		}
	}
	f.edits = append(f.edits, edited{to, messageID, m})
	return nil
}

func (f *fakeMessenger) editsMade() []edited {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]edited(nil), f.edits...)
}

func (f *fakeMessenger) unpinnedMsgs() []unpinned {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]unpinned(nil), f.unpins...)
}

func (f *fakeMessenger) LeaveChat(_ context.Context, chatID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.left = append(f.left, chatID)
	return f.leaveErr
}

func (f *fakeMessenger) messages() []sentMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]sentMessage(nil), f.sent...)
}

func (f *fakeMessenger) delivered() []sentTo {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]sentTo(nil), f.sends...)
}

func (f *fakeMessenger) leftChats() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.left...)
}
