# API — лабораторная работа №10

Базовый URL: `http://localhost:8080`

Все ответы — JSON. Ошибки имеют единый формат:

```json
{"error":{"code":"...","message":"...","details":{"field":"problem"}}}
```

## Аутентификация

Поддерживаются два способа:

1. **Bearer JWT** — `Authorization: Bearer <token>`.
2. **Cookie-сессия** — cookie `laba10_session` (HttpOnly), выдаётся при login/register.

Для cookie-сессии небезопасные методы (`POST`, `PUT`, `PATCH`, `DELETE`) требуют заголовок
`X-CSRF-Token`, значение которого совпадает с cookie `laba10_csrf`.

JWT: HS256, claims `sub`, `email`, `role`, `iss`, `jti`, `iat`, `nbf`, `exp`.

Роли: `user` (чтение), `admin` (полный доступ).

---

## Публичные маршруты

### `GET /health`

```json
{"status":"ok"}
```

### `POST /auth/register`

```json
{"name":"Alice","email":"alice@example.com","password":"secret123"}
```

`201 Created`

```json
{
  "data": {
    "token": "eyJhbGciOiJIUzI1NiIs...",
    "token_type": "Bearer",
    "expires_at": "2026-11-24T12:00:00Z",
    "csrf_token": "v1.XXXX.yyyy",
    "account": {"id":2,"name":"Alice","email":"alice@example.com","role":"user", "...": "..."}
  }
}
```

Ответ также устанавливает cookie `laba10_session` и `laba10_csrf`.

Ошибки: `409 email_taken`, `422 validation_failed`.

### `POST /auth/login`

```json
{"email":"admin@example.com","password":"admin123"}
```

`200 OK` — тело и cookie как у регистрации.
Ошибки: `401 invalid_credentials`.

---

## Защищённые маршруты

Без токена/cookie → `401 missing_token`; неверный или отозванный токен → `401 invalid_token`;
истёкший → `401 token_expired`. Недостаточная роль → `403 insufficient_role`.

### `GET /auth/me` — любой авторизованный

```json
{"data":{"id":1,"name":"Demo Admin","email":"admin@example.com","role":"admin", "...": "..."}}
```

### `GET /auth/csrf` — любой авторизованный

Выпускает новый CSRF-токен для текущей сессии.

```json
{"data":{"csrf_token":"v1.XXXX.yyyy","expires_at":"2026-11-24T12:00:00Z"}}
```

### `POST /auth/logout` — любой авторизованный

`204 No Content`. Сессия удаляется из БД, cookie стираются.

### `GET /auth/sessions` — любой авторизованный

Список активных сессий аккаунта. Хэши токенов не возвращаются.

```json
{
  "data": [
    {"current": true,  "created_at": "2026-11-23T12:00:00Z", "expires_at": "2026-11-24T12:00:00Z", "last_used_at": "2026-11-23T12:05:00Z"},
    {"current": false, "created_at": "2026-11-22T09:00:00Z", "expires_at": "2026-11-23T09:00:00Z", "last_used_at": "2026-11-22T18:30:00Z"}
  ]
}
```

### `DELETE /auth/sessions` — любой авторизованный

Завершает все сессии аккаунта, кроме текущей («выйти на других устройствах»).

```json
{"data":{"revoked":2}}
```

### `GET /users` — любой авторизованный

Параметры: `page`, `limit` (1–100), `name`, `email`, `age`, `min_age`, `max_age`,
`sort` (`id|name|email|age|created_at`), `order` (`asc|desc`).

```json
{
  "data": [{"id":1,"name":"Alice Johnson","email":"alice@example.com","age":28, "...": "..."}],
  "pagination": {"page":1,"limit":10,"total":12,"total_pages":2}
}
```

### `GET /users/{id}` — любой авторизованный

`200 OK` или `404 user_not_found`.

### `POST /users` — **admin**

```json
{"name":"Иван Петров","email":"ivan@example.com","age":30}
```

`201 Created` + `Location: /users/{id}`. Ошибки: `422 validation_failed`, `409 email_taken`.

### `PUT /users/{id}` — **admin**

```json
{"name":"Иван Сидоров","email":"ivan.sidorov@example.com","age":31}
```

`200 OK`, `404 user_not_found`.

### `DELETE /users/{id}` — **admin**

`204 No Content`, `404 user_not_found`.

### `GET /admin/accounts` — **admin**

```json
{"data":[{"id":1,"name":"Demo Admin","email":"admin@example.com","role":"admin", "...": "..."}]}
```

Хэши паролей не сериализуются.

### `GET /admin/stats` — **admin**

```json
{"data":{"accounts":3,"users":12,"admins":1,"regular_users":2,"generated_at":"2026-11-23T12:00:00Z"}}
```

---

## Пример: CSRF-проверка

```bash
# 1. login с сохранением cookie
curl -c jar.txt -X POST http://localhost:8080/auth/login \
     -H 'Content-Type: application/json' \
     -d '{"email":"admin@example.com","password":"admin123"}'

# 2. POST без заголовка → 403 csrf_token_missing
curl -b jar.txt -X POST http://localhost:8080/users \
     -H 'Content-Type: application/json' -d '{"name":"X","email":"x@example.com","age":20}'

# 3. взять csrf_token из ответа login или из cookie laba10_csrf
curl -b jar.txt -X POST http://localhost:8080/users \
     -H 'Content-Type: application/json' \
     -H "X-CSRF-Token: $CSRF" \
     -d '{"name":"X","email":"x@example.com","age":20}'
```

## Коды ошибок

| HTTP | code | Когда |
|------|------|-------|
| 400 | `invalid_json`, `unknown_field`, `invalid_parameter`, `invalid_id` | некорректный запрос |
| 401 | `missing_token`, `invalid_token`, `token_expired`, `invalid_credentials` | нет/неверный/истёкший токен |
| 403 | `insufficient_role` | роль не admin |
| 403 | `csrf_token_missing`, `csrf_token_invalid` | нет/неверный CSRF-токен |
| 404 | `user_not_found`, `account_not_found`, `not_found` | ресурс не найден |
| 405 | `method_not_allowed` | неподдерживаемый метод |
| 409 | `email_taken` | дубликат email |
| 413 | `body_too_large` | тело > 1 MiB |
| 422 | `validation_failed` | ошибки полей |
| 500 | `internal_error` | внутренняя ошибка |
