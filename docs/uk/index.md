---
layout: home

hero:
  name: Homelander
  text: Бот і сайт для вашого будинку
  tagline: Знає, хто мешканці, тримає лад у чатах громади і дає будинку власний сайт і кабінет мешканця. Працює на вашому сервері, один контейнер, один файл SQLite.
  image:
    src: /favicon.svg
    alt: Homelander
  actions:
    - theme: brand
      text: З чого почати
      link: /uk/getting-started
    - theme: alt
      text: Посібник адміністратора
      link: /uk/guide/
    - theme: alt
      text: Презентація
      link: /uk/presentation/
      target: _self
    - theme: alt
      text: GitHub
      link: https://github.com/igorrius/homelander-bot

features:
  - icon: 🪪
    title: Перевірені мешканці
    details: Людина реєструється з номером телефону і квартирою, адміністратор схвалює заявку, а бот привʼязує її акаунт Telegram. Вхід — одноразовим кодом у Telegram, без паролів. Персональні дані — за згодою, політику конфіденційності складено за вас.
  - icon: 💬
    title: Чати та мітки
    details: Бот веде список груп, форумів і тем, де він є. Ви чіпляєте на них мітки й надсилаєте повідомлення на мітку, а не на ID чату. Нові чати спочатку заглушені.
  - icon: ⚖️
    title: Покарання та оскарження
    details: Попередження, мут, бан, виключення чи видалення повідомлень — однією командою у відповідь. Можна послатися на пункт правил будинку. Мешканці оскаржують покарання в боті або в кабінеті.
  - icon: 📰
    title: Стрічка, сторінки й сайт
    details: Публікуйте новини в чати за мітками, ведіть правила будинку як нумеровані сторінки й опублікуйте головну сторінку — її напишете ви або ШІ-агент через MCP.
  - icon: 🏠
    title: Кабінет мешканця
    details: Вебзастосунок, який можна встановити (PWA). Мешканці бачать там своє житло, стрічку, правила і власні покарання — українською чи англійською.
  - icon: 🗳️
    title: Опитування й проєкти
    details: Опитування за принципом «одна квартира — один голос», явка й результати в чатах. Проєкти з етапами, необовʼязковим збором коштів і витратами, які веде команда, з живим повідомленням про стан у чатах і повністю з бота.
  - icon: 🏢
    title: Реєстр приміщень
    details: Будинки, підʼїзди й поверхи з кількох правил, площі, власники з частками й документами, які перевіряє адміністратор, і вивантаження для аудиту.
  - icon: 📊
    title: Звіти
    details: Опитування, проєкт, реєстр чи хто в Homelander — як PDF, картка в чати й людям за міткою та CSV. Підʼїзди в рейтингу, квартири на сітці там, де це дозволено. Власні звіти робить ваша ШІ-модель через MCP.
  - icon: 🛟
    title: Просто запустити, легко вберегти
    details: Один образ Docker для amd64 і arm64 (вистачить і Raspberry Pi) або Railway. Щоденні зашифровані резервні копії на диск, у S3 чи в Telegram.
---

<div class="home-shots">

## Як це виглядає

### Панель адміністратора

![Панель адміністратора: огляд](/screenshots/uk/admin-overview-light.webp){.shot .light-only}
![Панель адміністратора: огляд](/screenshots/uk/admin-overview-dark.webp){.shot .dark-only}

### Кабінет мешканця

<div class="shots-row">

![Кабінет на телефоні](/screenshots/uk/cabinet-home-light.webp){.shot .phone .light-only}
![Кабінет на телефоні](/screenshots/uk/cabinet-home-dark.webp){.shot .phone .dark-only}

![«Мої покарання» з оскарженням](/screenshots/uk/cabinet-penalties-light.webp){.shot .phone .light-only}
![«Мої покарання» з оскарженням](/screenshots/uk/cabinet-penalties-dark.webp){.shot .phone .dark-only}

![Форма реєстрації](/screenshots/uk/register-light.webp){.shot .phone .light-only}
![Форма реєстрації](/screenshots/uk/register-dark.webp){.shot .phone .dark-only}

</div>

### Картка звіту для чатів

![Звіт опитування: явка, сітка квартир за відповідями, результати](/screenshots/uk/report-poll-card.webp){.shot .card}

</div>
