<div align="center">

<img src="web/public/favicon.svg" width="96" height="96" alt="Логотип Homelander">

# Homelander

**Telegram-бот і сайт для житлової громади.**

Він знає, хто мешканці, тримає лад у чатах будинку<br>
і дає будинку власний сайт і кабінет мешканця.

[![CI](https://github.com/igorrius/homelander-bot/actions/workflows/ci.yml/badge.svg)](https://github.com/igorrius/homelander-bot/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/igorrius/homelander-bot?sort=semver)](https://github.com/igorrius/homelander-bot/releases)
[![Docs](https://img.shields.io/badge/docs-igorrius.github.io-228be6)](https://igorrius.github.io/homelander-bot/uk/)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

[English](README.md) · **Українська**

[Документація](https://igorrius.github.io/homelander-bot/uk/) ·
[З чого почати](https://igorrius.github.io/homelander-bot/uk/getting-started) ·
[Посібник адміністратора](https://igorrius.github.io/homelander-bot/uk/guide/) ·
[Релізи](https://github.com/igorrius/homelander-bot/releases)

</div>

---

## Навіщо

У кожному чаті будинку виникають ті самі питання: хто тут справді мешканець, як зберегти в чаті
ввічливість і де шукати інформацію, коли вона прокрутилася вгору. Homelander відповідає на них для
однієї громади — людей одного чи кількох будинків зі спільними чатами — і працює навіть на такому
маленькому компʼютері, як Raspberry Pi.

## Можливості

- 🪪 **Перевірені мешканці.** Люди подають заявку з телефоном, будинком і квартирою; адміністратор
  її схвалює, а бот привʼязує акаунт Telegram. Вхід — одноразовим кодом у Telegram, без паролів.
- 💬 **Чати й мітки.** Бот стежить за групами, форумами й темами, де він є. Повісьте на них мітки
  й надсилайте на мітку, а не за ID чату. Нові чати починають заглушеними.
- ⚖️ **Покарання й оскарження.** `/warn`, `/mute 24h 3.1`, `/ban 7d`, `/purge 6` відповіддю в чаті,
  з посиланням на пункт правил будинку. Людина отримує повідомлення в особисті й може оскаржити
  покарання.
- 📰 **Стрічка й сторінки.** Надсилайте новини в чати за мітками; ведіть правила як нумеровані
  сторінки в Markdown зі сталими якорями.
- 🏠 **Сайт і кабінет мешканця.** Публічна головна сторінка й кабінет, який можна встановити як
  застосунок (PWA), за адресою `/my`.
- 🤖 **ШІ-агенти через MCP.** Підключіть Claude чи ChatGPT, щоб вони оформили сайт і заповнили дані.
  Агент пише чернетки, а публікує адміністратор.
- 🛟 **Зашифровані резервні копії.** Щодня — на диск, в S3 або в групу Telegram, з ключем, який
  ніколи не залишає вашого компʼютера.
- 🌐 **Українська та англійська** всюди: панель, кабінет, бот і тексти, які пишуть адміністратори.

## Швидкий старт

Вам знадобиться бот від [@BotFather](https://t.me/BotFather) (з вимкненим режимом приватності),
Linux-машина з Docker і публічна адреса HTTPS.

```bash
mkdir ~/homelander && cd ~/homelander
# download compose.yaml and env.example from the newest release
cp env.example .env && chmod 600 .env   # fill in the required values
docker compose up -d
```

Потім поділіться номером телефону з ботом, щоб стати першим адміністратором, і пройдіть
[Перші кроки](https://igorrius.github.io/homelander-bot/uk/guide/).

| Де запускати | Інструкція |
|---|---|
| Ваш сервер або Raspberry Pi (Docker Compose) | [deploy-docker](https://igorrius.github.io/homelander-bot/uk/deploy-docker) |
| Railway | [deploy-railway](https://igorrius.github.io/homelander-bot/uk/deploy-railway) |
| Один бінарний файл | [без Docker](https://igorrius.github.io/homelander-bot/uk/deploy-docker#without-docker) |

Кожен реліз публікує підписаний образ для `amd64` і `arm64` (`ghcr.io/igorrius/homelander-bot`),
бінарні файли й готовий `compose.yaml`.

## Документація

Повна документація — на **[igorrius.github.io/homelander-bot](https://igorrius.github.io/homelander-bot/uk/)**,
українською та англійською. Її джерело — тека [`docs/`](docs), українські сторінки — у
[`docs/uk/`](docs/uk):

- **Встановлення:** [Docker](docs/uk/deploy-docker.md), [Railway](docs/uk/deploy-railway.md),
  [налаштування](docs/uk/configuration.md), [налаштування Telegram-бота](docs/uk/telegram-bot-setup.md)
- **Посібник адміністратора:** [перші кроки](docs/uk/guide/index.md), [люди](docs/uk/guide/people.md),
  [чати](docs/uk/guide/chats.md), [модулі](docs/uk/guide/modules.md), [покарання](docs/uk/guide/penalties.md),
  [сайт](docs/uk/guide/site.md), [кабінет](docs/uk/guide/cabinet.md), [команди бота](docs/uk/guide/bot-commands.md)
- **Обслуговування:** [резервні копії](docs/uk/backups.md), [оновлення](docs/uk/upgrading.md),
  [ШІ-агенти (MCP)](docs/uk/mcp.md)

## Технології

| | |
|---|---|
| Бекенд | Go, один процес, SQLite (один файл) |
| Веб | React, Mantine, TanStack Query, Vite — вбудовано в бінарний файл |
| Бот | Telegram Bot API, long polling або webhook |
| Документація | VitePress, публікується на GitHub Pages |

## Розробка

```bash
cp .env.example .env   # a test bot token goes here; never commit it
make build             # the web app and the binary
make run               # http://localhost:8080
make test              # Go and web tests
make docs-dev          # the docs site with live reload
```

Потрібні Go 1.27 і Node.js 26. Подробиці (англійською): [docs/development.md](docs/development.md).
Рішення записано як [ADR](docs/adr/README.md). Гілка `main` захищена: відкривайте pull request.

## Ліцензія

[MIT](LICENSE)
