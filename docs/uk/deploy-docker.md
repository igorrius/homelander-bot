# Запуск через Docker Compose {#running-with-docker-compose}

Одне розгортання Homelander обслуговує одну громаду: один контейнер і один том на будь-якому
Linux-сервері з Docker. Підійде й Raspberry Pi 4/5 чи інша 64-бітна ARM-плата: образ зібрано для
`amd64` і `arm64`. Щоб запустити на Railway, див. [deploy-railway.md](deploy-railway.md).

## Що потрібно {#what-you-need}

- Docker із плагіном Compose (`docker compose version`).
- **Публічна адреса HTTPS** для сервісу, наприклад `https://homes.example.com`. Мешканці відкривають
  посилання для входу й реєстрації з Telegram, а `PUBLIC_URL` має бути `https` (звичайний `http`
  дозволено лише для `localhost`, щоб спробувати). Див. [HTTPS](#https) нижче.
- Телефон із Telegram: цей номер стане першим адміністратором.

## 1. Створіть бота {#1-create-the-bot}

У @BotFather: `/newbot`, потім `/setprivacy` → **Disable**. Подробиці — у кроці 1
[deploy-railway.md](deploy-railway.md#1-create-the-production-bot) і в розділі
[Налаштування Telegram-бота](telegram-bot-setup.md).

## 2. Завантажте файли {#2-get-the-files}

З найновішого релізу на [сторінці Releases](https://github.com/igorrius/homelander-bot/releases)
завантажте `compose.yaml` і `env.example` (це `.env.example` з репозиторію) у порожню папку,
наприклад `~/homelander`. `compose.yaml` з релізу привʼязаний до своєї мінорної лінійки (наприклад,
`:0.3`), тож `pull` приносить лише виправлення.

```bash
cd ~/homelander
cp env.example .env
chmod 600 .env
```

## 3. Заповніть `.env` {#3-fill-in-env}

Кожну змінну пояснено в самому файлі. Мінімум:

| Змінна | Значення |
|---|---|
| `APP_SECRET` | результат `openssl rand -hex 32` |
| `PUBLIC_URL` | ваша адреса HTTPS, наприклад `https://homes.example.com` |
| `TELEGRAM_BOT_TOKEN` | токен із кроку 1 |
| `BOOTSTRAP_ADMIN_PHONE` | ваш номер, наприклад `+380…`; потрібен лише доти, доки не зʼявиться перший адміністратор |
| `TRUST_PROXY` | `true`, коли перед сервісом стоїть зворотний проксі чи тунель (звичайна ситуація) |

`DATABASE_PATH` залиште закоментованою: образ зберігає базу даних у `/data`, а це і є том.
`TELEGRAM_UPDATES=polling` (за замовчуванням) не потребує вхідних зʼєднань від Telegram. Щоб
натомість використовувати вебхук, задайте `TELEGRAM_UPDATES=webhook` і `TELEGRAM_WEBHOOK_SECRET`.

Ніколи не комітьте `.env` і нікуди його не вставляйте.

## 4. Запустіть {#4-start}

```bash
docker compose up -d
docker compose logs -f homelander   # wait for "listening … version=v0.x.y"
```

`http://localhost:8080/healthz` має відповідати `{"status":"ok"}`.

## HTTPS {#https}

Контейнер працює через звичайний HTTP на порту 8080, тож перед ним потрібне щось, що обробляє HTTPS.

- **Зворотний проксі на тій самій машині**, наприклад [Caddy](https://caddyserver.com), який сам
  отримує сертифікат. Додайте другий сервіс у `compose.yaml` або запустіть його на хості з таким
  `Caddyfile`:

  ```
  homes.example.com {
      reverse_proxy localhost:8080
  }
  ```

  Домен має вказувати на цю машину, а порти 80 і 443 мають бути доступні ззовні.
- **Тунель**, коли машина стоїть удома за NAT: сервіс тунелів дає публічне імʼя з HTTPS, яке
  пересилає запити на `localhost:8080`, без відкритих портів. Домен не потрібен: див.
  [Без власного домену](no-domain.md) (Tailscale Funnel).

В обох випадках задайте `TRUST_PROXY=true` і після кроку 5 перевірте IP клієнта. Якщо після цього
сервіс доступний лише через проксі, змініть `ports` на `"127.0.0.1:8080:8080"`.

## 5. Перший адміністратор і громада {#5-first-admin-and-the-community}

Виконайте кроки 8 і 9 з [deploy-railway.md](deploy-railway.md#8-become-the-first-admin), підставивши
свій `PUBLIC_URL` замість домену.

## Резервні копії {#backups}

Сервіс щодня сам робить резервні копії в том (`/data/backups`). Створіть ключ шифрування на сторінці
**Бекапи**, а потім зберігайте копії поза машиною: додайте в `.env` змінні `BACKUP_S3_*` приватного
S3-сумісного бакета ([Сховище S3](backups.md#s3-storage)), налаштуйте бота, щоб він надсилав їх у
приватну групу Telegram ([Telegram](backups.md#telegram)), або копіюйте папку деінде звичними
інструментами. Усе про резервні копії й відновлення — у [backups.md](backups.md).

Том `homelander-data` містить усі дані: базу, `backups/` і скани модуля
[Власність](guide/property.md) у `documents/`. `docker compose down` його зберігає, а `docker compose down -v`
видаляє.

## Оновлення {#upgrading}

Прочитайте [upgrading.md](upgrading.md). Для патча достатньо:

```bash
docker compose pull && docker compose up -d
```

## Без Docker {#without-docker}

До кожного релізу також додано окремий виконуваний файл для кожної платформи:
`homelander_<version>_linux_amd64.tar.gz`, `…_linux_arm64.tar.gz` і `…_darwin_arm64.tar.gz`, з
вбудованим вебзастосунком.

```bash
tar -xzf homelander_0.3.1_linux_arm64.tar.gz
cd homelander_0.3.1_linux_arm64
cp /path/to/env.example .env     # fill it in; DATABASE_PATH defaults to ./data/homelander.db
set -a; . ./.env; set +a; ./homelander
```

На сервері запускайте його від окремого користувача під systemd, з `EnvironmentFile=`, що вказує на
`.env`. Шляхи, які там використовуються, показано в [backups.md](backups.md#linux-box-systemd).

## Перевірка образу (необовʼязково) {#checking-the-image-optional}

У [upgrading.md](upgrading.md#checking-that-an-image-is-genuine-optional) показано, як перевірити
підпис образу й контрольні суми релізу.
