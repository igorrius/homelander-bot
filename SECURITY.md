# Security policy

[Українською](#політика-безпеки)

Homelander runs real communities and keeps residents' personal data, so we take reports seriously.

## Reporting a vulnerability

Please **do not open a public issue** for a vulnerability. Report it privately through GitHub:
**Security → Report a vulnerability** on this repository
([direct link](https://github.com/igorrius/homelander-bot/security/advisories/new)).

Say what is affected, how to reproduce it and what an attacker gains. We answer within 7 days, keep you
posted, and credit you in the advisory unless you prefer otherwise.

## Supported versions

Only the latest release gets security fixes. Instances that follow the major image tag (`:1`, as the
Railway template does) receive them automatically; see [docs/upgrading.md](docs/upgrading.md).

## Scope

In scope: this repository's code, its release images and the default deployment files. Out of scope: a
community's own content and settings, attacks that need an admin account (admins are trusted with the
whole community) unless they break a boundary the product draws, such as the module and page sandboxes
or MCP scopes, and denial of service by sheer volume.

---

# Політика безпеки

## Як повідомити про вразливість

Будь ласка, **не створюйте публічний issue** про вразливість. Повідомте приватно через GitHub:
**Security → Report a vulnerability** у цьому репозиторії
([пряме посилання](https://github.com/igorrius/homelander-bot/security/advisories/new)).

Опишіть, що вразливе, як це відтворити і що отримує нападник. Ми відповідаємо протягом 7 днів, тримаємо
вас у курсі і згадуємо вас у бюлетені, якщо ви не проти.

## Підтримувані версії

Виправлення безпеки виходять лише для останнього релізу. Інсталяції, що стежать за мажорним тегом образу
(`:1`, як шаблон Railway), отримують їх автоматично; див. [docs/uk/upgrading.md](docs/uk/upgrading.md).

## Що входить

Входить: код цього репозиторію, образи релізів і типові файли розгортання. Не входить: зміст і налаштування
конкретної громади, атаки, що потребують облікового запису адміністратора (адміністраторам довірено всю
громаду), якщо вони не ламають межу, яку проводить продукт, як-от пісочниці модулів і сторінок
чи дозволи MCP, і відмова в обслуговуванні простою кількістю запитів.
