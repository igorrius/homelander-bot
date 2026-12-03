#!/usr/bin/env bash
# Tries the projects module in the bot with a real Telegram test bot, in one command:
#
#   scripts/try-projects.sh            # keeps the data of earlier runs
#   scripts/try-projects.sh --fresh    # starts from an empty database
#
# It builds Homelander, runs it on http://localhost:8088 with your test bot
# (long polling, no domain needed), makes you the admin, and prepares a test:
# a house, your apartment (owner), a label on your test group, and a published
# project with a collection, expenses and two stages. Then it lists what to
# check in the bot. Ctrl+C stops it.
#
# It asks for the bot token without showing it and never writes it to disk.
# Use a separate test bot, not the one of your real community.
set -euo pipefail

cd "$(dirname "$0")/.."
DIR="${HOMELANDER_TRY_DIR:-$HOME/.cache/homelander-try-projects}"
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

LABEL=$(api GET /admin/labels | jq -r '[.[] | select(.name=="test-projects")][0].id // empty')
[[ -n "$LABEL" ]] || LABEL=$(api POST /admin/labels '{"name":"test-projects","description":"Test group for projects"}' | jq -r .id)

cat <<EOF

3. Optional: add @$BOT to a test group from your Telegram account and make it an
   admin with the right to pin messages. Without a group you still test the bot
   dialogs; only the status message in the chat is skipped.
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
	echo "   No group: everything happens in your private chat with the bot."
fi

# The project: collection and expenses on, two stages, the first one collecting with an equal suggestion.
# You are the admin, so the bot gives you every team button; your apartment 1 counts, so you also get
# «Я вніс(ла)» — and, the project having no Money member, its Confirm / Reject come to you too.
P=$(api POST /admin/projects '{"title":"Тест: акумулятор для світла в підʼїзді","summary":"Перевірка проєктів у боті."}' | jq -r .id)
api PATCH "/admin/projects/$P" "{\"collectionOn\":true,\"expensesOn\":true,\"labelIds\":$LABELS,\"payWays\":[{\"kind\":\"jar\",\"url\":\"https://send.monobank.ua/jar/test\"},{\"kind\":\"account\",\"recipient\":\"ОСББ «Тест»\",\"iban\":\"UA213223130000026007233566001\",\"purpose\":\"Внесок на акумулятор\"},{\"kind\":\"cash\",\"text\":\"старості підʼїзду\"}]}" >/dev/null
api POST "/admin/projects/$P/stages" '{"title":"Акумулятор та інвертор"}' >/dev/null
api POST "/admin/projects/$P/stages" '{"title":"Проводка в підʼїзді"}' >/dev/null
STAGE=$(api GET "/admin/projects/$P" | jq -r '.stages[0].id')
api PATCH "/admin/projects/$P/stages/$STAGE" '{"target":2000000,"collectionOpen":true,"suggest":"equal"}' >/dev/null
api POST "/admin/projects/$P/publish" >/dev/null

cat <<EOF

Ready. Project #$P is published. In the private chat with @$BOT check:

  Resident
    □ /projects lists it with «етапи 0 з 2»; a tap opens the card: money, how to pay (IBAN as copyable
      text), the suggested amount for your apartment, «💰 Я вніс(ла)» and the team's buttons
    □ «💰 Я вніс(ла)» → a wrong amount (abc) is asked again → 250 → a way → «Пропустити» → «Надіслати»
    □ a message with «Підтвердити» / «Відхилити» comes to you (no Money member: admins confirm)
    □ the card shows «чекає підтвердження» and «↩️ Відкликати»; «Відкликати» asks first
    □ «✖️ Скасувати» at any step returns to the card; a step left for 15 minutes ends the dialog
  Money
    □ «➕ Записати внесок» → type 1 → pick «кв. 1» from the matches → 300 → «Готівка» → «Сьогодні» → «Зберегти»
    □ «🧾 Додати витрату» → send a receipt photo or a PDF (a .txt is refused), «Готово» → 1500 → «Кабель» →
      the stage → «Зберегти»; the expense with its file is in the panel
  Work
    □ «✅ Закрити етап» → the stage → send two photos as an album → «Готово» → a note → «Закрити етап»
  Project
    □ «🔒 Закрити збір» → «Закрити»; «🔓 Відкрити збір» → the stage → «Відкрити»
    □ «📣 Опублікувати статус» → «Опублікувати»$( [[ -n "$CHAT" ]] && echo " — the group gets the status message;
      its buttons open the card in the bot" || echo " — without a group the bot says the labels reach no chat")

  The panel: $BASE/admin/modules/projects/$P (sign in with your phone and a code from the bot).
  A team member who is not an admin: add a user in the panel, give them a tick in the project's team,
  let them share their phone with @$BOT, and try /projects from their account.

Ctrl+C stops Homelander; run the script again to make another test project on the same data.
EOF
wait "$SERVER"
