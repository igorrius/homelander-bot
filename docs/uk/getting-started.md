# З чого почати {#getting-started}

Від нуля до робочої громади — приблизно за пів години.

## Що потрібно {#what-you-need}

- **Telegram-бот.** Створіть його в [@BotFather](https://t.me/BotFather) командою `/newbot`, потім
  вимкніть режим приватності (`/setprivacy` → **Disable**), щоб бот бачив повідомлення в групах.
- **Місце, де він працюватиме.** Будь-яка 64-бітна машина з Linux і Docker (VPS, домашній сервер,
  Raspberry Pi 4/5) або акаунт Railway для встановлення в один клік.
- **Публічна адреса HTTPS.** Мешканці відкривають посилання для входу й реєстрації з Telegram. Її
  дасть зворотний проксі, наприклад Caddy, або тунель, якщо машина стоїть за NAT; без власного
  домену див. [Без власного домену](no-domain.md).
- **Ваш телефон із Telegram.** Його номер стане першим адміністратором.

## Оберіть, як запускати {#choose-how-to-run-it}

| | [Docker Compose](deploy-docker.md) | [Railway, в один клік](deploy-railway.md#one-click) |
|---|---|---|
| Де | Ваш власний сервер або Raspberry Pi | Хмара Railway |
| HTTPS | Ви ставите перед ним Caddy чи тунель | Railway дає домен |
| Оновлення | `docker compose pull && docker compose up -d` | Виправлення встановлюються самі |
| Вартість | Ваше обладнання | 30 днів безкоштовно, далі $5 на місяць ([деталі](deploy-railway.md#cost)) |

До кожного [релізу](https://github.com/igorrius/homelander-bot/releases) також додано окремий
виконуваний файл для Linux (`amd64`, `arm64`) і macOS (`arm64`) з вбудованим вебзастосунком. Див.
[Без Docker](deploy-docker.md#without-docker).

## Коротко (Docker) {#the-short-version-docker}

```bash
mkdir ~/homelander && cd ~/homelander
# download compose.yaml and env.example from the newest release into this folder
cp env.example .env && chmod 600 .env
# fill in APP_SECRET, PUBLIC_URL, TELEGRAM_BOT_TOKEN, BOOTSTRAP_ADMIN_PHONE, TRUST_PROXY
docker compose up -d
```

Далі:

1. Відкрийте свого бота в Telegram, натисніть **Start**, а потім **📱 Поділитися номером** — з
   телефона, номер якого вказано в `BOOTSTRAP_ADMIN_PHONE`. Тепер ви перший адміністратор.
2. Відкрийте `https://<ваша адреса>/login` і введіть номер телефону — код прийде в бот.
3. Пройдіть [Перші кроки](guide/index.md) з посібника адміністратора: назвіть громаду, додайте
   будинки, підключіть чати й закріпіть посилання на реєстрацію.

Усі змінні пояснено в розділі [Налаштування](configuration.md).

## Що далі {#after-that}

- Увімкніть зашифровані [резервні копії](backups.md) і зберігайте копію поза машиною.
- Стежте за релізами на GitHub (**Watch → Custom → Releases**) і прочитайте [Оновлення](upgrading.md).
- За бажанням підключіть [ШІ-агента](mcp.md), щоб оформити головну сторінку.

## Щось не так? {#something-is-wrong}

- `https://<ваша адреса>/healthz` має відповідати `{"status":"ok"}`.
- Рядок журналу `listening … version=v0.x.y` означає, що застосунок запустився, і показує його версію.
- Бот мовчить у групах: режим приватності ще ввімкнено, або бота додали до того, як ви його вимкнули.
  Видаліть бота з групи й додайте знову. Див. [Налаштування Telegram-бота](telegram-bot-setup.md).
- Інші симптоми й способи їх усунути: [Railway → Коли щось не так](deploy-railway.md#when-something-is-wrong).
