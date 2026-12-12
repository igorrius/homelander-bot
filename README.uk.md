<div align="center">

<img src="web/public/favicon.svg" width="96" height="96" alt="Логотип Homelander">

# Homelander

**Telegram-бот і сайт для житлової громади.**

Він знає, хто мешканці, тримає лад у чатах будинку<br>
і дає будинку власний сайт і кабінет мешканця.

[![CI](https://github.com/igorrius/homelander-bot/actions/workflows/ci.yml/badge.svg?event=pull_request)](https://github.com/igorrius/homelander-bot/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/igorrius/homelander-bot?sort=semver)](https://github.com/igorrius/homelander-bot/releases)
[![Docs](https://img.shields.io/badge/docs-igorrius.github.io-228be6)](https://igorrius.github.io/homelander-bot/uk/)
[![License: Apache 2.0](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

[English](README.md) · **Українська**

[Документація](https://igorrius.github.io/homelander-bot/uk/) ·
[З чого почати](https://igorrius.github.io/homelander-bot/uk/getting-started) ·
[Посібник адміністратора](https://igorrius.github.io/homelander-bot/uk/guide/) ·
[Презентація](https://igorrius.github.io/homelander-bot/uk/presentation/) ·
[Релізи](https://github.com/igorrius/homelander-bot/releases)

</div>

<p align="center"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/uk/admin-overview-dark.webp"><img src="docs/public/screenshots/uk/admin-overview-light.webp" alt="Панель адміністратора: огляд із новими заявками й посиланням для реєстрації"></picture></p>

---

## Навіщо

У кожному чаті будинку виникають ті самі питання: хто тут справді мешканець, як зберегти в чаті
ввічливість і де шукати інформацію, коли вона прокрутилася вгору. Homelander відповідає на них для
однієї громади — людей одного чи кількох будинків зі спільними чатами — і працює навіть на такому
маленькому компʼютері, як Raspberry Pi.

## Можливості

- 🪪 **Перевірені мешканці.** Люди подають заявку з телефоном і своєю квартирою, яку знаходять за
  номером; адміністратор її схвалює, а бот привʼязує акаунт Telegram. Анкета відкривається просто в
  Telegram, з уже підтвердженим телефоном. Вхід — одноразовим кодом у Telegram, без паролів.
- 🔐 **Персональні дані за згодою.** Для кожної мети свій текст згоди й готова політика
  конфіденційності. Коли текст змінюється, бот надсилає людям новий з кнопкою «Погоджуюся», а огляд
  адміністратора показує, хто ще має погодитися. Мешканці бачать і завантажують усе, що громада про
  них зберігає.
- 🏢 **Житловий фонд.** Усі квартири, магазини, паркомісця й комори кожного будинку: за кілька
  хвилин створюються з правил поверхів і виправляються на сітці поверхів. Площі й кімнати
  завантажуються з таблиці з попереднім переглядом; сайт показує лише кількість і загальну площу.
- 📜 **Власність.** Хто і в якій частці володіє кожним приміщенням, довіреності й скани документів;
  кожен запис адміністратор звіряє з паперами, уся історія зберігається. Мешканці надсилають свої
  документи з кабінету, а бот повідомляє їм результат; інших власників вони не бачать. Кожен скан має
  окрему зашифровану копію.
- 💬 **Чати й мітки.** Бот стежить за групами, форумами й темами, де він є. Повісьте мітки на них і
  на людей та надсилайте на мітку, а не за ID чату: повідомлення на мітку отримують її чати, теми й
  люди (в особисті). Один вибір міток у всій панелі. Нові чати починають заглушеними.
  Модулі можуть пускати мешканців у закриту групу будинку, давати їм теги учасника з підʼїздом чи
  квартирою і прибирати повідомлення про вхід ([Від реєстрації до групи](docs/uk/guide/resident-group.md)).
- ⚖️ **Покарання й оскарження.** `/warn`, `/mute 24h 3.1`, `/ban 7d`, `/purge 6` відповіддю в чаті,
  з посиланням на пункт правил будинку. Людина отримує повідомлення в особисті й може оскаржити
  покарання.
- 📰 **Стрічка й сторінки.** Надсилайте новини в чати за мітками й закріплюйте в Telegram важливі
  оголошення (відключення, збори), доки вони актуальні; ведіть правила як нумеровані сторінки в
  Markdown зі сталими якорями.
- 🗳 **Опитування, прості й розширені.** Мешканці бачать один розділ «Опитування», а вид обираєте
  ви. Просте опитування — одне питання: голосують лише ті мешканці, кого ви обрали, квартира може
  рахуватися одним голосом (ви обираєте, які типи приміщень голосують), кожен голосує особисто з
  ботом або в кабінеті; чат отримує закріплене оголошення з явкою, а наприкінці — підсумки.
  Розширене — багатосторінкова форма (варіанти, так/ні, числа, дати, телефон, фото, приміщення з
  житлового фонду) з питаннями за умовами; одна відповідь на квартиру, на людину або для людей із
  міткою; мешканці відповідають у кабінеті й можуть зберегти чернетку.
- 📊 **Звіти.** Опитування, проєкт, реєстр власності чи хто в Homelander як PDF, картка для чату й
  CSV: явка, гроші чи охоплення за підʼїздами, результати, смуги етапів, сітка квартир. Відкритий рівень для мешканців і закритий для адмінів;
  жодного імені чи телефону. Власні звіти й презентації робить ШІ-модель через MCP з тих самих даних.
- 🏗 **Проєкти.** Камери, новий акумулятор для світла в підʼїздах, заміна батарей поетапно: у
  кожного проєкту видно, для кого він (громада, будинки чи підʼїзди), є етапи зі статусами й способи
  оплати, а веде його з кабінету власна команда з правами в цьому проєкті. Мешканці стежать за ним у
  кабінеті й на сторінках сайту `/projects`. Мешканці повідомляють «Я вніс(ла)», а команда
  підтверджує це в кабінеті чи одним натиском у боті; підсумки й рекомендовану суму (ніколи не борг)
  бачать усі, а хто скільки вніс — лише команда. Витрати з чеками (мешканці бачать, скільки
  витрачено, а рядки — лише коли команда їх показує), записи про закриття етапів із фото й актами і
  CSV внесків і витрат. Повідомлення про статус у чатах (бот оновлює його, коли змінюються роботи й
  цифри, а коли проєкт готовий — показує підсумок і відкріплює) та оновлення проєкту як дописи Стрічки.
  Бот — повноцінний канал: `/projects` і картки проєктів, «Я вніс(ла)» коротким діалогом, а команда
  записує внески, додає витрати з фото чеків, закриває етапи з фото, публікує статус і відкриває збір
  просто з Telegram.
- 🚗 **Авто й «викликати власника».** Мешканці реєструють свої авто в кабінеті; авто заблокувало
  виїзд — будь-хто вводить номер (`/car` у боті або в кабінеті) й одразу досягає всіх власників.
  Власник відповідає **Іду** або надсилає свій телефон, лише тому, хто викликав; ніхто не відповів —
  дізнаються адміністратори. Номери збігаються, хоч як їх введено, у форматі будь-якої країни. Викликати
  власників може й модуль камери номерів.
- 🏠 **Сайт і кабінет мешканця.** Публічна головна сторінка й кабінет, який можна встановити як
  застосунок (PWA), за адресою `/my`. Власний сайт (із zip або від ШІ-агента) стоїть під шапкою
  Homelander або займає все вікно з невеликим віджетом входу; він приходить однією відповіддю,
  перемикає сторінки без мерехтіння, підлаштовується під світлу й темну тему і може першим показати
  мешканцю його власний підʼїзд.
- 🧑‍💼 **Адміністратори й оператори.** Оператори ведуть щоденну роботу (мешканці, чати, новини,
  опитування, покарання, проєкти); система (ролі, модулі, ШІ-агенти, сервісні акаунти, сайт, бекапи)
  лишається за адміністраторами, і кожен адміністратор дізнається в боті, коли хтось отримує доступ.
- 🧭 **Огляд адміністратора.** З нього відкривається панель: що чекає на адміністратора (заявки, чати,
  перевірка власності, апеляції, пропозиції, зупинені модулі), попередження про налаштування і громада
  одним поглядом.
- 🤖 **ШІ-агенти через MCP.** Підключіть Claude чи ChatGPT, щоб вони оформили сайт, заповнили дані,
  налаштували житловий фонд за фото й таблицями, вели мітки, чати, мови й налаштування та зробили
  власні звіти (слайди, плакати) з даних звітів. Агент пише чернетки й робить безпечні зміни; ризикові
  (видалення, ширша видимість) стають пропозиціями, які застосовує адміністратор, а телефони
  приховано.
  Сайт може описати власні налаштування (святкова тема за датами, банер), які адміністратор перемикає
  в панелі без нової версії.
- 🧩 **Модулі від ШІ.** Опишіть, що потрібно будинку, наприклад щоранковий прогноз погоди в чаті, і
  агент створить, протестує й запропонує модуль; він працює в пісочниці лише з тими дозволами, які
  схвалив адміністратор, і пише в чати та людям на мітках, які ви оберете. Пристрої передають йому
  дані через його вебхуки сервісним акаунтом, він викликає вебхуки інших систем і пристрої в мережі
  будинку, які вказав адміністратор, а системи мешканців читають його дані своїми API-токенами. Див. [Модуль разом зі ШІ-агентом](docs/uk/guide/build-a-module.md) і
  [плейбук модулів](docs/uk/guide/module-playbook.md) з рецептами модулів, які вже створили громади.
- 🛟 **Зашифровані резервні копії.** Щодня — на диск, в S3 або в групу Telegram, з ключем, який
  ніколи не залишає вашого компʼютера.
- 📈 **Метрики.** Живий дашборд у панелі, `/metrics` у боті, зведення стану для ШІ-агентів і
  Prometheus `/metrics` у внутрішній мережі для вашого моніторингу.
- 🌐 **Мови вашої громади.** Українська й англійська вбудовані; вимкніть непотрібну або додайте будь-яку
  іншу мову пакетом, який перекладе ваш ШІ-агент. Панель, кабінет, бот і тексти адміністраторів
  ідуть за увімкненими мовами.

## Скриншоти

<table>
<tr><td align="center" width="33%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/uk/cabinet-home-dark.webp"><img src="docs/public/screenshots/uk/cabinet-home-light.webp" alt="Кабінет мешканця" width="240"></picture><br><sub>Кабінет мешканця</sub></td> <td align="center" width="33%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/uk/cabinet-penalties-dark.webp"><img src="docs/public/screenshots/uk/cabinet-penalties-light.webp" alt="Мої покарання й оскарження" width="240"></picture><br><sub>Мої покарання й оскарження</sub></td> <td align="center" width="33%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/uk/register-dark.webp"><img src="docs/public/screenshots/uk/register-light.webp" alt="Реєстрація" width="240"></picture><br><sub>Реєстрація</sub></td></tr>
</table>

<table>
<tr><td align="center" width="50%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/uk/admin-chats-dark.webp"><img src="docs/public/screenshots/uk/admin-chats-light.webp" alt="Чати, теми й мітки"></picture><br><sub>Чати, теми й мітки</sub></td><td align="center" width="50%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/uk/admin-penalties-dark.webp"><img src="docs/public/screenshots/uk/admin-penalties-light.webp" alt="Покарання"></picture><br><sub>Покарання</sub></td></tr>
<tr><td align="center" width="50%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/uk/home-dark.webp"><img src="docs/public/screenshots/uk/home-light.webp" alt="Вбудована головна сторінка"></picture><br><sub>Вбудована головна сторінка</sub></td><td align="center" width="50%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/uk/rules-dark.webp"><img src="docs/public/screenshots/uk/rules-light.webp" alt="Правила з нумерованими пунктами"></picture><br><sub>Правила з нумерованими пунктами</sub></td></tr>
</table>

Знято командою `make screenshots` на вигаданій демо-громаді: усі імена й телефони вигадані.

## Швидкий старт

Вам знадобиться бот від [@BotFather](https://t.me/BotFather) з вимкненим режимом приватності
(`/setprivacy` → **Disable**) і телефон із Telegram.

**В один клік на Railway** — без сервера й терміналу:

[![Deploy on Railway](https://railway.com/button.svg)](https://railway.com/deploy/homelander?referralCode=6mpzOK&utm_medium=integration&utm_source=button&utm_campaign=homelander)

Вставте токен бота й свій телефон, натисніть **Deploy**. Перші 30 днів на Railway безкоштовні, далі
вистачає тарифу Hobby ($5 на місяць); ціни встановлює Railway, актуальні — на
[railway.com/pricing](https://railway.com/pricing). Покроково:
[Railway → В один клік](https://igorrius.github.io/homelander-bot/uk/deploy-railway#one-click).

**На власному сервері** — Linux-машина з Docker і публічна адреса HTTPS:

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
| Railway, в один клік | [deploy-railway](https://igorrius.github.io/homelander-bot/uk/deploy-railway#one-click) |
| Вдома, без домену | [no-domain](https://igorrius.github.io/homelander-bot/uk/no-domain) |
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
  [чати](docs/uk/guide/chats.md), [модулі](docs/uk/guide/modules.md),
  [модуль разом зі ШІ](docs/uk/guide/build-a-module.md), [покарання](docs/uk/guide/penalties.md),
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
cp .env.example .env   # сюди — токен тестового бота; ніколи не комітьте його
make build             # вебзастосунок і бінарник
make run               # http://localhost:8080
make test              # тести Go і вебзастосунку
make docs-dev          # сайт документації з живим оновленням
make screenshots       # перезняти скриншоти на вигаданій демо-громаді
```

Потрібні Go 1.27 і Node.js 26. Подробиці (англійською): [docs/development.md](docs/development.md).
Рішення записано як [ADR](docs/adr/README.md). Гілка `main` захищена: відкривайте pull request.

## Ліцензія

Homelander поширюється за [ліцензією Apache 2.0](LICENSE). Якщо ви поширюєте його або форк,
збережіть файл [NOTICE](NOTICE): у ньому назва проєкту й посилання на цей репозиторій.
Чому саме ця ліцензія (англійською): [ADR-0002](docs/adr/0002-apache-2-license.md).
