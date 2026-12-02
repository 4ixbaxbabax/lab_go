# Лабораторная работа №10 — защита данных и API

Все задания реализованы на Go (стандартная библиотека + `modernc.org/sqlite` для хранения).

| № | Задание | Где реализовано |
|---|---------|-----------------|
| 1 | Хэширование MD5 / SHA-256 / SHA-512 + проверка целостности | `cmd/security` (`hash`, `verify`), `internal/cryptoutil` |
| 2 | Симметричное шифрование AES c секретным ключом | `cmd/security aes`, `internal/cryptoutil` |
| 3 | RSA-ключи в файлах, подпись и проверка, передача между сторонами | `cmd/security` (`keygen`, `sign`, `verify-sign`, `demo`) |
| 4 | TLS-канал: TCP-сервер/клиент, проверка сертификата, mTLS | `cmd/tls-server`, `cmd/tls-client`, `cmd/certgen`, `internal/tlsutil` |
| 5 | JWT-аутентификация, защищённые маршруты, роли admin/user | `cmd/server`, `internal/api`, `internal/token` |
| 6 | CSRF-защита и серверные сессии | `internal/csrf`, `internal/api` (middleware + `sessions`) |

## Быстрый старт

```bash
go build ./...
go test ./...
```

### 1-3. Утилита безопасности

```bash
go run ./cmd/security help

# Хэши
go run ./cmd/security hash -algo sha256 -text "hello"
go run ./cmd/security hash -algo md5    -file document.pdf

# Проверка целостности
go run ./cmd/security verify -algo sha256 -text "hello" -hash 2cf24dba...

# AES-256-GCM (ключ выводится из пароля через PBKDF2-HMAC-SHA256)
go run ./cmd/security aes encrypt -text "секрет" -key "пароль"
go run ./cmd/security aes decrypt -ciphertext "<конверт>" -key "пароль"

# Ключи, подпись, проверка
go run ./cmd/security keygen -out keys/alice
go run ./cmd/security sign        -key keys/alice-private.pem -text "сообщение" -out msg.sig
go run ./cmd/security verify-sign -key keys/alice-public.pem  -text "сообщение" -sig msg.sig

# Асимметричное шифрование для получателя
go run ./cmd/security encrypt-asym -key keys/bob-public.pem  -text "секрет"
go run ./cmd/security decrypt-asym -key keys/bob-private.pem -ciphertext "<base64>"

# Полная демонстрация «Алиса → Боб»
go run ./cmd/security demo

# Разбор и проверка JWT (для задания 5)
go run ./cmd/security jwt -token "<jwt>"
go run ./cmd/security jwt -token "<jwt>" -secret "$env:JWT_SECRET"
```

### 4. TLS и взаимная аутентификация

```bash
go run ./cmd/certgen -dir certs          # CA + серверный + клиентский сертификаты

# Терминал 1
go run ./cmd/tls-server -addr localhost:8443 -certs certs -mutual

# Терминал 2
go run ./cmd/tls-client -addr localhost:8443 -certs certs            # интерактивно
go run ./cmd/tls-client -addr localhost:8443 -certs certs -message PING

# Демонстрация отказа: без клиентского сертификата сервер закрывает соединение
go run ./cmd/tls-client -addr localhost:8443 -certs certs -no-client-cert -message PING
```

Протокол: одна строка — один запрос (`PING`, `TIME`, `WHOAMI`, `QUIT`, любой текст → эхо).

### 5-6. Защищённый REST API

```bash
# Секрет JWT должен быть не короче 32 байт и постоянным между перезапусками
set JWT_SECRET=demo-secret-0123456789abcdef0123456789abcdef     # Windows
export JWT_SECRET=demo-secret-0123456789abcdef0123456789abcdef  # Linux/macOS

go run ./cmd/server -seed -addr :8080 -db users.db

# Демо-аккаунт администратора: admin@example.com / admin123
go run ./cmd/client                       # Bearer JWT
go run ./cmd/client -cookie               # HttpOnly-cookie + X-CSRF-Token
```

Автоматическая проверка всех сценариев (401, 403, CSRF, logout):

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\api-smoke.ps1
```

## Реализованные механизмы

### Хэширование
* `cryptoutil.Hash`, `HashReader`, `VerifyHash` — MD5, SHA-256, SHA-512.
* Имена алгоритмов нормализуются (`SHA-256`, `sha_256` → `sha256`).
* Сравнение хэшей выполняется через `crypto/subtle.ConstantTimeCompare`.

### Симметричное шифрование
* AES-256-GCM; ключ 32 байта выводится из пароля PBKDF2-HMAC-SHA256, 210 000 итераций, случайная соль 16 байт.
* Каждое шифрование использует новый nonce (12 байт).
* Конверт `laba10-aes-gcm-v1$salt$nonce$ciphertext` аутентифицируется целиком: имя схемы передаётся в GCM как additional data.
* Неверный ключ и повреждённый шифротекст дают одинаковую ошибку `ErrDecrypt` (без oracle).

### Асимметричное шифрование и подпись
* RSA-2048+, закрытый ключ — PKCS#8 PEM с правами `0600`, открытый — PKIX PEM.
* Подпись — RSA-PSS с SHA-256 (`rsa.PSSSaltLengthEqualsHash`).
* Шифрование произвольной длины — гибридное: случайный AES-256-GCM ключ, обёрнутый RSA-OAEP-SHA256.
* `security demo` показывает: подпись верна только с ключом автора, изменение сообщения отклоняется, расшифровать может только владелец закрытого ключа.

### TLS и mTLS
* Локальный CA (ECDSA P-256) подписывает серверный сертификат для `localhost`/`127.0.0.1`/`::1` и клиентский сертификат.
* `MinVersion: TLS 1.2`; на практике согласуется TLS 1.3.
* Клиент доверяет только локальному CA (`RootCAs`) и проверяет имя (`ServerName`).
* Сервер с `-mutual` использует `tls.RequireAndVerifyClientCert`: соединение без клиентского сертификата отклоняется.
* Отпечаток сертификата SHA-256 печатается сервером и клиентом для сверки вне канала.

### JWT и RBAC
* HS256, подпись HMAC-SHA256, проверка `alg` (токены `alg=none` отклоняются).
* Claims: `sub`, `email`, `role`, `iss`, `jti`, `iat`, `nbf`, `exp`.
* Каждый токен дополнительно регистрируется в таблице `sessions` (хранится только SHA-256 токена), поэтому logout отзывает доступ немедленно.
* Роли:
  * `user` — чтение `/users`, `/users/{id}`, `/auth/me`;
  * `admin` — плюс создание/изменение/удаление пользователей, `/admin/accounts`, `/admin/stats`.
* Недостаточная роль → `403 insufficient_role` с указанием требуемой и текущей роли.

### CSRF и сессии
* При login/register выдаются два cookie:
  * `laba10_session` — JWT, `HttpOnly`, `SameSite=Lax`;
  * `laba10_csrf` — CSRF-токен, читаемый JavaScript (`HttpOnly=false`).
* CSRF-токен — `v1.<nonce>.<HMAC>`; HMAC привязан к SHA-256 токена сессии, поэтому токен одного пользователя бесполезен для другого.
* Проверка double-submit: заголовок `X-CSRF-Token` должен совпадать с cookie **и** проходить серверную HMAC-проверку.
* CSRF проверяется только для **небезопасных** методов (`POST/PUT/PATCH/DELETE`) при аутентификации по cookie. Запросы с `Authorization: Bearer` не подвержены CSRF и не требуют заголовка.
* `GET /auth/csrf` выпускает новый CSRF-токен для текущей сессии.
* `POST /auth/logout` удаляет сессию из БД и стирает обе cookie.
* Управление сессиями:
  * `GET /auth/sessions` — список активных сессий аккаунта (`current`, `created_at`, `expires_at`, `last_used_at`);
  * `DELETE /auth/sessions` — отзыв всех сессий, кроме текущей;
  * `last_used_at` обновляется при активности (не чаще раза в минуту), поэтому список показывает реальные устройства/входы;
  * `DeleteExpiredSessions` вызывается при каждом логине, просроченные сессии не накапливаются.
* Ответы содержат `Cache-Control: no-store` для auth-маршрутов и защитные заголовки (`X-Content-Type-Options`, `X-Frame-Options`, CSP).

## Структура проекта

```
cmd/
  security/     утилита: хэши, AES, RSA, подпись, демо
  certgen/      генерация локального PKI
  tls-server/   TCP-сервер поверх TLS + mTLS
  tls-client/   TLS-клиент с проверкой сертификата
  server/       REST API (JWT + RBAC + CSRF + сессии)
  client/       интерактивный клиент (Bearer или cookie)
internal/
  cryptoutil/   хэши, AES-GCM, RSA, PKCS#8/PKIX, RSA-PSS, гибридное шифрование
  token/        JWT HS256
  csrf/         подписанные session-bound CSRF-токены
  tlsutil/      CA, серверные и клиентские сертификаты, tls.Config
  api/          маршруты, middleware, handlers, RBAC, CSRF, cookies
  auth/         PBKDF2-хэширование паролей (из лаб. 9)
  client/       HTTP-клиент API
  config/       флаги и переменные окружения
  model/        доменные типы
  store/        SQLite + миграции
  validation/   валидация запросов
scripts/
  api-smoke.ps1 сквозная проверка API
```

## Переменные окружения

| Переменная | По умолчанию | Назначение |
|------------|--------------|------------|
| `ADDR` | `:8080` | адрес API |
| `DB_PATH` | `users.db` | файл SQLite |
| `SEED` | `false` | создать демо-данные |
| `TOKEN_TTL` | `24h` | время жизни JWT/сессии |
| `JWT_SECRET` | генерируется | ключ HS256 (≥ 32 байт) |
| `CSRF_SECRET` | производный от JWT | ключ HMAC для CSRF |
| `COOKIE_SECURE` | `false` | флаг `Secure` у cookie (включать за HTTPS) |
| `TLS_ADDR` | `localhost:8443` | адрес TLS-сервера/клиента |
| `TLS_CERT_DIR` | `certs` | каталог PKI |

## Замечания по безопасности

* Демо-пароль `admin123` создаётся только с `-seed`; в реальном развёртывании его нужно сменить.
* `-insecure` и `-no-client-cert` у TLS-клиента существуют исключительно для демонстрации отказа; в продакшене их использовать нельзя.
* Пароли хранятся как PBKDF2-HMAC-SHA256 (210 000 итераций, случайная соль).
* Токены и CSRF-секреты в БД не хранятся в открытом виде (только SHA-256 JWT).
* Ограничение размера тела запроса — 1 MiB, неизвестные JSON-поля отклоняются.
