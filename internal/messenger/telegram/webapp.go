package telegram

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ErrInitData is any launch data of a Mini App that is not Telegram's, is too
// old or names no user.
var ErrInitData = errors.New("telegram: invalid mini app init data")

// InitDataMaxAge is how old a Mini App's launch data may be: a form opened in
// Telegram is filled in within the hour the bot's registration link lives.
const InitDataMaxAge = 24 * time.Hour

// SignInitData makes launch data as Telegram would for the user with the given
// id opening a Mini App of the bot with botToken at the given time; for the
// offline demo and tests.
func SignInitData(botToken string, userID int64, at time.Time) string {
	v := url.Values{}
	v.Set("auth_date", strconv.FormatInt(at.Unix(), 10))
	v.Set("user", fmt.Sprintf(`{"id":%d}`, userID))
	pairs := []string{"auth_date=" + v.Get("auth_date"), "user=" + v.Get("user")}
	v.Set("hash", hex.EncodeToString(initDataMAC(botToken, pairs)))
	return v.Encode()
}

func initDataMAC(botToken string, pairs []string) []byte {
	sort.Strings(pairs)
	key := hmac.New(sha256.New, []byte("WebAppData"))
	key.Write([]byte(botToken))
	mac := hmac.New(sha256.New, key.Sum(nil))
	mac.Write([]byte(strings.Join(pairs, "\n")))
	return mac.Sum(nil)
}

// VerifyInitData checks the launch data (Telegram.WebApp.initData) of a Mini
// App opened from this bot, as Telegram documents it: the hash is the
// HMAC-SHA256 of the other fields, sorted and joined by newlines, keyed with
// HMAC-SHA256("WebAppData", bot token). It returns the Telegram id of the user
// who opened it.
func VerifyInitData(botToken, initData string, now time.Time, maxAge time.Duration) (string, error) {
	if botToken == "" || initData == "" || len(initData) > 8192 {
		return "", ErrInitData
	}
	vals, err := url.ParseQuery(initData)
	if err != nil {
		return "", ErrInitData
	}
	got, err := hex.DecodeString(vals.Get("hash"))
	if err != nil || len(got) != sha256.Size {
		return "", ErrInitData
	}
	pairs := make([]string, 0, len(vals))
	for k, v := range vals {
		if k == "hash" {
			continue
		}
		if len(v) != 1 {
			return "", ErrInitData
		}
		pairs = append(pairs, k+"="+v[0])
	}
	if !hmac.Equal(initDataMAC(botToken, pairs), got) {
		return "", ErrInitData
	}
	at, err := strconv.ParseInt(vals.Get("auth_date"), 10, 64)
	if err != nil {
		return "", ErrInitData
	}
	if age := now.Sub(time.Unix(at, 0)); age > maxAge || age < -5*time.Minute {
		return "", ErrInitData
	}
	var user struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(vals.Get("user")), &user); err != nil || user.ID <= 0 {
		return "", ErrInitData
	}
	return strconv.FormatInt(user.ID, 10), nil
}
