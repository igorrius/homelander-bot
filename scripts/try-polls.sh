#!/usr/bin/env bash
# Tries the polls module with a real Telegram test bot, in one command:
#
#   scripts/try-polls.sh            # keeps the data of earlier runs
#   scripts/try-polls.sh --fresh    # starts from an empty database
#
# It builds Homelander, runs it on http://localhost:8088 with your test bot
# (long polling, no domain needed), makes you the admin, and prepares a test:
# a house, your apartment (owner), a label on your test group, and an open
# poll announced there. Then it lists what to check. Ctrl+C stops it.
#
# It asks for the bot token without showing it and never writes it to disk.
# Use a separate test bot, not the one of your real community.
set -euo pipefail

cd "$(dirname "$0")/.."
DIR="${HOMELANDER_TRY_DIR:-$HOME/.cache/homelander-try-polls}"
PORT="${PORT:-8088}"
BASE="http://localhost:$PORT"
mkdir -p "$DIR"

for tool in curl jq make go npm; do
	command -v "$tool" >/dev/null || { echo "Needs $tool." >&2; exit 1; }
done

# An earlier run that is still going.
if [[ -f "$DIR/pid" ]] && kill -0 "$(cat "$DIR/pid")" 2>/dev/null; then
	echo "Stopping the previous run…"
	kill "$(cat "$DIR/pid")" 2>/dev/null || true
	sleep 1
fi
rm -f "$DIR/pid"
if [[ "${1:-}" == "--fresh" ]]; then
	rm -f "$DIR"/homelander.db* "$DIR/phone"
	rm -rf "$DIR/backups"
fi

# The token is found in whatever was pasted (a whole BotFather message works
# too). An empty answer takes it from the clipboard.
TOKEN_RE='[0-9]{5,}:[A-Za-z0-9_-]{30,}'
if [[ -z "${TELEGRAM_BOT_TOKEN:-}" ]]; then
	read -rsp "Test bot token (from @BotFather, hidden; Enter alone takes it from the clipboard): " TELEGRAM_BOT_TOKEN || true
	echo
	if [[ -z "$TELEGRAM_BOT_TOKEN" ]]; then
		for paste in "wl-paste -n" "xclip -o -selection clipboard" "xsel -ob" "pbpaste"; do
			command -v "${paste%% *}" >/dev/null && TELEGRAM_BOT_TOKEN=$($paste 2>/dev/null) && break
		done
	fi
fi
FOUND=$(printf '%s' "$TELEGRAM_BOT_TOKEN" | grep -oE "$TOKEN_RE" | head -1 || true)
if [[ -z "$FOUND" ]]; then
	CLEAN=$(printf '%s' "$TELEGRAM_BOT_TOKEN" | tr -d '[:space:][:cntrl:]')
	# Only when it is not a token: its shape (9 digit, a Latin letter, • anything else) helps tell what was pasted.
	SHAPE=$(printf '%s' "$CLEAN" | head -c 60 | sed -E 's/[0-9]/9/g; s/[A-Za-z]/a/g; s/[^9a:_-]/•/g')
	echo "No bot token in what came in: ${#CLEAN} characters shaped like $SHAPE" >&2
	echo "A token looks like 123456789:AAH… Copy it from @BotFather → /mybots → your bot → API Token," >&2
	echo "then run this again and press Enter at the question to take it from the clipboard." >&2
	exit 1
fi
TELEGRAM_BOT_TOKEN=$FOUND
BOT=$(curl -fs "https://api.telegram.org/bot${TELEGRAM_BOT_TOKEN}/getMe" | jq -r '.result.username // empty' || true)
[[ -n "$BOT" ]] || { echo "Telegram refused this token." >&2; exit 1; }
echo "Bot: @$BOT"

if [[ -f "$DIR/phone" ]]; then
	PHONE=$(cat "$DIR/phone")
else
	read -rp "Your phone, the one in your Telegram (+380…): " PHONE
	echo "$PHONE" >"$DIR/phone"
fi
[[ -f "$DIR/secret" ]] || head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n' >"$DIR/secret"

echo "Building…"
make build >"$DIR/build.log" 2>&1 || { echo "Build failed, see $DIR/build.log" >&2; exit 1; }

APP_SECRET=$(cat "$DIR/secret") PUBLIC_URL="$BASE" HTTP_ADDR="127.0.0.1:$PORT" \
	TELEGRAM_BOT_TOKEN="$TELEGRAM_BOT_TOKEN" TELEGRAM_UPDATES=polling \
	DATABASE_PATH="$DIR/homelander.db" BOOTSTRAP_ADMIN_PHONE="$PHONE" \
	DEFAULT_LOCALE=uk TZ="${TZ:-Europe/Kyiv}" UPDATE_CHECK_DISABLED=true LOG_LEVEL=info \
	./homelander >"$DIR/homelander.log" 2>&1 &
SERVER=$!
echo "$SERVER" >"$DIR/pid"
trap 'kill $SERVER 2>/dev/null || true; rm -f "$DIR/pid"' EXIT
unset TELEGRAM_BOT_TOKEN

for _ in $(seq 60); do
	curl -fs "$BASE/healthz" >/dev/null 2>&1 && break
	kill -0 "$SERVER" 2>/dev/null || { echo "Homelander stopped, see $DIR/homelander.log" >&2; exit 1; }
	sleep 0.5
done
echo "Homelander is running at $BASE (log: $DIR/homelander.log)"

COOKIE=""
api() { # api METHOD PATH [JSON] → the answer's body; fails on an error status
	local out code
	out=$(curl -sS -w '\n%{http_code}' -X "$1" "$BASE/api/v1$2" -H 'X-Requested-With: homelander' \
		-H 'Content-Type: application/json' ${COOKIE:+-H "Cookie: $COOKIE"} ${3:+--data "$3"})
	code=${out##*$'\n'}
	out=${out%$'\n'*}
	if [[ "$code" -ge 400 ]]; then
		echo "$1 $2 → $code $out" >&2
		return 1
	fi
	printf '%s' "$out"
}

cat <<EOF

1. In Telegram open @$BOT, press Start and share your phone with the button.
   The bot answers that you are the admin (or that you are linked, on a later run).
EOF
read -rp "   Press Enter when it has answered… "

api POST /auth/code "{\"phone\":\"$PHONE\"}" >/dev/null
read -rp "2. Enter the six-digit code the bot just sent you: " CODE
HEADERS=$(mktemp)
curl -sS -D "$HEADERS" -o /dev/null -X POST "$BASE/api/v1/auth/verify" -H 'X-Requested-With: homelander' \
	-H 'Content-Type: application/json' --data "{\"phone\":\"$PHONE\",\"code\":\"$CODE\"}"
COOKIE=$(grep -i '^set-cookie:' "$HEADERS" | head -1 | sed -E 's/^[Ss]et-[Cc]ookie: ([^;]+).*/\1/' | tr -d '\r')
rm -f "$HEADERS"
[[ -n "$COOKIE" ]] || { echo "Signing in failed: wrong code?" >&2; exit 1; }

# A house, and you as an owner of apartment 1 in it.
HOUSE=$(api GET /admin/houses | jq -r '.[0].id // empty')
[[ -n "$HOUSE" ]] || HOUSE=$(api POST /admin/houses '{"name":"Будинок 1"}' | jq -r .id)
# Its apartments come from the premises register: two floors of five, numbered 1–10.
APT=$(api GET "/admin/stock/$HOUSE" | jq -r '[.premises[] | select(.number=="1")][0].id // empty')
if [[ -z "$APT" ]]; then
	api POST "/admin/houses/$HOUSE/premises/apply" '{"rules":[{"floorFrom":1,"floorTo":2,"perFloor":5,"type":"apartment","start":1}],"dryRun":false}' >/dev/null
	APT=$(api GET "/admin/stock/$HOUSE" | jq -r '[.premises[] | select(.number=="1")][0].id')
fi
OWNER=$(api GET /admin/statuses | jq -r '[.[] | select(.code=="owner")][0].id')
ME=$(api GET /me)
MYID=$(jq -r .id <<<"$ME")
api PATCH "/admin/users/$MYID" '{"isResident":true}' >/dev/null
if [[ $(jq '.residencies | length' <<<"$ME") == 0 ]]; then
	api POST "/admin/users/$MYID/residencies" "{\"premiseId\":$APT,\"statusId\":$OWNER}" >/dev/null
fi

LABEL=$(api GET /admin/labels | jq -r '[.[] | select(.name=="test-polls")][0].id // empty')
[[ -n "$LABEL" ]] || LABEL=$(api POST /admin/labels '{"name":"test-polls","description":"Test group for polls"}' | jq -r .id)

cat <<EOF

3. Optional: add @$BOT to a test group from your Telegram account and make it an
   admin with the right to pin messages. Without a group you still test the ballot
   in the bot, the cabinet and closing; the chat announcement and results are skipped.
EOF
read -rp "   Press Enter when it is in the group, or Enter right away to go without one… "
CHAT=""
for _ in $(seq 5); do
	CHAT=$(api GET /admin/chats | jq -c '[.[] | select(.state!="left" and .kind!="private")] | last // empty')
	[[ -n "$CHAT" ]] && break
	sleep 1
done
LABELS="[]"
if [[ -n "$CHAT" ]]; then
	CHATID=$(jq -r .id <<<"$CHAT")
	echo "   Group: $(jq -r .title <<<"$CHAT")"
	[[ $(jq -r .state <<<"$CHAT") == accepted ]] || api POST "/admin/chats/$CHATID/accept" >/dev/null
	api POST "/admin/chats/$CHATID/unmute" >/dev/null || true
	api PUT "/admin/chats/$CHATID/labels" "{\"labelIds\":[$LABEL]}" >/dev/null
	LABELS="[$LABEL]"
else
	echo "   No group: the poll goes to your private chat with the bot only."
fi

# The poll: owners vote, one apartment = one vote, ends in 15 minutes.
ENDS=$(date -u -d '+15 minutes' +%Y-%m-%dT%H:%M:00Z 2>/dev/null || date -u -v+15M +%Y-%m-%dT%H:%M:00Z)
POLL=$(api POST /admin/polls "{\"question\":\"Тест: ставимо лавку біля підʼїзду?\",\"description\":\"Перевірка опитувань на тестовому боті.\",\"statusIds\":[$OWNER],\"labelIds\":$LABELS,\"endsAt\":\"$ENDS\"}" | jq -r .id)
api POST "/admin/polls/$POLL/publish" >/dev/null

cat <<EOF

Ready. Poll #$POLL is open for 15 minutes. Check:

  In the private chat with @$BOT
    □ a ballot came: «За» / «Проти»
    □ a press: buttons disappear, «⏳ Приймаю голос…», then «✅ Ваш голос: …» and «Змінити голос»
    □ «Змінити голос» → another answer → the vote changes; pressing the same answer changes nothing
    □ /polls lists the poll

  In the panel: $BASE/admin/modules/polls/$POLL
    □ the vote, who cast it and its history; CSV export
    □ «Завершити зараз»: the ballot in the bot shows the final state
  In the cabinet: $BASE/my/polls/$POLL

  A second person of the same flat (another Telegram account): add them in the panel
  (Users → Add, apartment 1, a status), let them share their phone with @$BOT, then
  vote from both: the second one is asked «Змінити голос квартири?».

The admin panel at $BASE/admin signs in with your phone and a code from the bot.
Ctrl+C stops Homelander; run the script again to start another poll on the same data.
EOF
if [[ -n "$CHAT" ]]; then
	cat <<EOF
  In the group too
    □ the announcement is pinned silently, with the turnout and «🗳 Голосувати»
    □ «🗳 Голосувати» opens the bot with a fresh ballot
    □ within ~1.5 minutes of your vote the turnout in the announcement changes
    □ after «Завершити зараз» the announcement becomes «Голосування завершено», is unpinned,
      and the group gets the results with bars

EOF
fi
wait "$SERVER"
