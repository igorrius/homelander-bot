package telegram_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/messenger/telegram"
)

const miniAppToken = "123456:TEST-token"

// signInitData builds launch data the way Telegram signs it.
func signInitData(token string, fields map[string]string) string {
	pairs := make([]string, 0, len(fields))
	for k, v := range fields {
		pairs = append(pairs, k+"="+v)
	}
	sort.Strings(pairs)
	key := hmac.New(sha256.New, []byte("WebAppData"))
	key.Write([]byte(token))
	mac := hmac.New(sha256.New, key.Sum(nil))
	mac.Write([]byte(strings.Join(pairs, "\n")))
	q := url.Values{}
	for k, v := range fields {
		q.Set(k, v)
	}
	q.Set("hash", hex.EncodeToString(mac.Sum(nil)))
	return q.Encode()
}

func TestVerifyInitData(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	fields := func(at time.Time, user string) map[string]string {
		return map[string]string{"auth_date": strconv.FormatInt(at.Unix(), 10), "query_id": "AAH",
			"user": user, "signature": "sig"}
	}
	good := signInitData(miniAppToken, fields(now.Add(-time.Minute), `{"id":2001,"first_name":"Ivan"}`))
	if id, err := telegram.VerifyInitData(miniAppToken, good, now, telegram.InitDataMaxAge); err != nil || id != "2001" {
		t.Fatalf("good = %q, %v", id, err)
	}
	bad := map[string]string{
		"other bot":  signInitData("999:other", fields(now, `{"id":2001}`)),
		"too old":    signInitData(miniAppToken, fields(now.Add(-25*time.Hour), `{"id":2001}`)),
		"future":     signInitData(miniAppToken, fields(now.Add(time.Hour), `{"id":2001}`)),
		"no user":    signInitData(miniAppToken, map[string]string{"auth_date": strconv.FormatInt(now.Unix(), 10)}),
		"tampered":   strings.Replace(good, "2001", "2002", 1),
		"no hash":    "auth_date=1&user=%7B%22id%22%3A1%7D",
		"empty":      "",
		"bad escape": "%zz",
	}
	for name, data := range bad {
		if _, err := telegram.VerifyInitData(miniAppToken, data, now, telegram.InitDataMaxAge); !errors.Is(err, telegram.ErrInitData) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if id, err := telegram.VerifyInitData(miniAppToken, telegram.SignInitData(miniAppToken, 7, now), now, telegram.InitDataMaxAge); err != nil || id != "7" {
		t.Fatalf("SignInitData = %q, %v", id, err)
	}
	if _, err := telegram.VerifyInitData("", good, now, telegram.InitDataMaxAge); !errors.Is(err, telegram.ErrInitData) {
		t.Error("no bot token accepted")
	}
}
