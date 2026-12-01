# Оновлення {#upgrading}

Це стосується громади, яка працює на **релізі**: Docker Compose ([deploy-docker.md](deploy-docker.md)),
Railway з образу ([deploy-railway.md](deploy-railway.md)) або бінарний файл. Сервіс на Railway,
який збирається з `main`, оновлюється сам після кожного злиття.

## Версії {#versions}

Релізи мають теги `vX.Y.Z`. Поки перше число — 0:

- **Новий патч** (`0.3.1` → `0.3.2`) лише виправляє помилки. Від вас при оновленні нічого не
  потрібно.
- **Нова мінорна версія** (`0.3` → `0.4`) додає можливості. Вона може вимагати ваших дій: нової
  обов'язкової змінної, зміненого значення за замовчуванням або зміни даних, перед якою варто
  зробити бекап. Що саме — написано в **Upgrade notes** релізу.

Образ публікується як `ghcr.io/igorrius/homelander-bot` з такими тегами:

- `0.3.2` — точна версія;
- `0.3` — найновіший патч гілки 0.3;
- `latest` — найновіший реліз. Він ніколи не відстежує `main`.

Тримайтеся мінорного тегу на кшталт `0.3`, а на наступну мінорну версію переходьте свідомо.

## Як дізнатися про нову версію {#how-you-find-out}

- **Стежте за релізами на GitHub:** репозиторій → **Watch → Custom → Releases**.
- **У панелі адміністратора:** релізна збірка раз на день питає GitHub про найновіший реліз. Якщо
  він новіший, унизу меню адміністратора з'являється «Доступна v0.4.0» з посиланням на нотатки до
  релізу. Мешканці цього не бачать. Запит анонімний і нічого не передає про вашу громаду;
  `UPDATE_CHECK_DISABLED=true` його вимикає. Збірки з `main` нічого не перевіряють.

## Кроки {#steps}

1. **Прочитайте Upgrade notes** кожного релізу між вашим і новим на
   [сторінці Releases](https://github.com/igorrius/homelander-bot/releases). Вашу версію видно в
   рядку журналу під час запуску: `listening … version=v0.3.1`.
2. **Зробіть бекап.** На сторінці **Бекапи** в панелі адміністратора або командою
   `docker compose exec homelander /homelander backup`. Див. [backups.md](backups.md). Перед
   мінорним оновленням збережіть копію поза сервером.
   **Необов'язково, для мінорної версії, у нотатках якої є зміна даних:** спершу прорепетируйте її
   на копії. Маючи на комп'ютері копію репозиторію, Go і Python 3, завантажте цей бекап і виконайте

   ```bash
   scripts/rehearse-upgrade.sh --from homelander-….db.age --identity backup-key.txt --to v0.4.0
   ```

   Скрипт відкриває бекап у тимчасовій теці, дає новій версії змігрувати копію і порівнює людей,
   квартири й голоси до і після; `OK` означає, що нічого не загубилося. Сервер він не чіпає. `--to`
   приймає тег, гілку або `pr:<номер>`; `--from s3:latest` працює, якщо задані змінні
   `BACKUP_S3_*`. Потім видаліть теку, яку він покаже: у ній дані мешканців.
3. **Оновіть.**
   - **У межах своєї мінорної гілки:**
     - Compose: `docker compose pull && docker compose up -d`.
     - Railway: із [шаблону в один клік](deploy-railway.md#one-click) або з увімкненим
       автооновленням патчів нічого робити не треба: Railway встановить патч уночі. Інакше зробіть
       повторний деплой сервісу.
   - **На нову мінорну версію:** спершу змініть тег, а потім зробіть те саме.
     - Compose: змініть тег у `compose.yaml`, наприклад `:0.3` → `:0.4`.
     - Railway із шаблону: сервіс → **Settings → Source**, змініть тег образу, наприклад
       `ghcr.io/igorrius/homelander-bot:0.3` → `:0.4`, і зробіть деплой.
     - Railway з `.railway/railway.ts`: змініть `imageTag`, потім виконайте `railway config plan` і
       `railway config apply`.
     - Бінарний файл: завантажте новий архів і замініть файл.
4. **Перевірте**, що `/healthz` відповідає `{"status":"ok"}`, у журналі видно нову версію і ви
   можете увійти.
5. **Відкотитися** — означає відновити бекап із кроку 2 ([backups.md → Відновлення](backups.md#restore))
   і запустити старішу версію. Міграції бази йдуть лише вперед, тож старіша версія не запуститься
   на базі, яку вже змігрувала новіша.

## Перевірка справжності образу (необов'язково) {#checking-that-an-image-is-genuine-optional}

Кожен релізний образ підписується в GitHub Actions без збереженого ключа. За допомогою
[cosign](https://docs.sigstore.dev/cosign/system_config/installation/):

```bash
cosign verify ghcr.io/igorrius/homelander-bot:0.3 \
  --certificate-identity-regexp '^https://github.com/igorrius/homelander-bot/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Щоб перевірити файли релізу, завантажте їх поруч із `SHA256SUMS` і `SHA256SUMS.sigstore.json`,
а потім виконайте:

```bash
cosign verify-blob SHA256SUMS --bundle SHA256SUMS.sigstore.json \
  --certificate-identity-regexp '^https://github.com/igorrius/homelander-bot/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum -c SHA256SUMS --ignore-missing
```

З GitHub CLI команда `gh attestation verify oci://ghcr.io/igorrius/homelander-bot:0.3 --repo
igorrius/homelander-bot` перевіряє, де зібрано образ.
