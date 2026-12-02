# Документация API

Базовый URL: `http://localhost:8080`

Все ответы — JSON в кодировке UTF-8.

- Успешный одиночный ресурс: `{"data": {...}}`
- Успешный список: `{"data": [...], "pagination": {...}}`
- Ошибка: `{"error": {"code": "...", "message": "...", "details": {...}}}`

Защищённые маршруты требуют заголовок:

```
Authorization: Bearer <token>
```

Токен выдаётся `POST /auth/register` и `POST /auth/login`. Время жизни по
умолчанию — 24 часа (настраивается флагом сервера `-token-ttl`).

Общие заголовки ответа:

| Заголовок | Описание |
|-----------|----------|
| `Content-Type` | `application/json; charset=utf-8` (кроме 204) |
| `X-Request-ID` | id запроса (клиент может передать свой, он будет возвращён) |
| `Location` | адрес созданного ресурса (`POST /users`, `POST /auth/register`) |
| `Allow` | допустимые методы (только 405) |
| `WWW-Authenticate` | `Bearer realm="laba9"` (только 401) |

---

## 1. Проверка живости

### GET /health

Публичный маршрут.

Ответ `200 OK`:

```json
{"status":"ok"}
```

---

## 2. Регистрация

### POST /auth/register

Публичный маршрут. Создаёт аккаунт и сразу выдаёт токен.

Тело запроса:

| Поле | Тип | Обязательно | Правила |
|------|-----|-------------|---------|
| `name` | string | да | 2..100 символов, пробелы по краям обрезаются |
| `email` | string | да | корректный email, ≤ 254 символов, уникальный, нижний регистр |
| `password` | string | да | 8..128 символов |

#### Пример

```bash
curl -X POST http://localhost:8080/auth/register \
  -H "Content-Type: application/json" \
  -d '{"name":"Alice","email":"alice@example.com","password":"secret123"}'
```

#### Ответ `201 Created`

```json
{
  "data": {
    "token": "3xJ...opaque...9Q",
    "token_type": "Bearer",
    "expires_at": "2026-11-23T15:29:50Z",
    "account": {
      "id": 2,
      "name": "Alice",
      "email": "alice@example.com",
      "role": "user",
      "created_at": "2026-11-22T15:29:50.123Z",
      "updated_at": "2026-11-22T15:29:50.123Z"
    }
  }
}
```

#### Ошибки

| HTTP | Код | Когда |
|------|-----|-------|
| 400 | `invalid_json` / `unknown_field` | проблемы с телом |
| 409 | `email_taken` | email уже занят |
| 422 | `validation_failed` | не прошли правила полей |

---

## 3. Вход

### POST /auth/login

Публичный маршрут.

Тело запроса:

| Поле | Тип | Обязательно |
|------|-----|-------------|
| `email` | string | да |
| `password` | string | да |

#### Пример

```bash
curl -X POST http://localhost:8080/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"alice@example.com","password":"secret123"}'
```

#### Ответ `200 OK`

Формат совпадает с ответом регистрации. Каждый вход создаёт **новую** сессию,
старые токены продолжают работать.

#### Ошибки

| HTTP | Код | Когда |
|------|-----|-------|
| 401 | `invalid_credentials` | неверный email или пароль |
| 422 | `validation_failed` | пустые/некорректные поля |

---

## 4. Текущий аккаунт

### GET /auth/me

Требует Bearer-токен.

#### Ответ `200 OK`

```json
{
  "data": {
    "id": 2,
    "name": "Alice",
    "email": "alice@example.com",
    "role": "user",
    "created_at": "2026-11-22T15:29:50.123Z",
    "updated_at": "2026-11-22T15:29:50.123Z"
  }
}
```

#### Ошибки

| HTTP | Код | Когда |
|------|-----|-------|
| 401 | `missing_token` | нет заголовка `Authorization` |
| 401 | `invalid_token` | токен неизвестен/отозван |
| 401 | `token_expired` | истёк срок жизни |

---

## 5. Выход

### POST /auth/logout

Требует Bearer-токен. Удаляет только сессию текущего токена.

#### Ответ `204 No Content`

Тело отсутствует.

Повторный вызов с тем же токеном вернёт `401 invalid_token`.

---

## 6. Получить список пользователей

### GET /users

Требует Bearer-токен.

Query-параметры (все необязательные):

| Параметр | Тип | По умолчанию | Ограничения | Описание |
|----------|-----|--------------|-------------|----------|
| `page` | integer | `1` | ≥ 1 | номер страницы |
| `limit` | integer | `10` | 1..100 | размер страницы |
| `name` | string | — | — | поиск по подстроке имени |
| `email` | string | — | — | поиск по подстроке email |
| `age` | integer | — | 0..150 | точный возраст |
| `min_age` | integer | — | 0..150 | возраст не меньше |
| `max_age` | integer | — | 0..150 | возраст не больше |
| `sort` | string | `id` | `id`, `name`, `email`, `age`, `created_at` | поле сортировки |
| `order` | string | `asc` | `asc`, `desc` | направление сортировки |

Фильтры комбинируются через **И** (AND). `min_age` не может быть больше `max_age`.

#### Пример

```
GET /users?page=1&limit=2&name=ali&min_age=20&max_age=40&sort=age&order=desc
Authorization: Bearer <token>
```

#### Ответ `200 OK`

```json
{
  "data": [
    {
      "id": 1,
      "name": "Alice Johnson",
      "email": "alice@example.com",
      "age": 28,
      "created_at": "2026-11-08T15:10:44.350Z",
      "updated_at": "2026-11-08T15:10:44.350Z"
    }
  ],
  "pagination": {
    "page": 1,
    "limit": 2,
    "total": 1,
    "total_pages": 1
  }
}
```

#### Ошибки

| HTTP | Код | Когда |
|------|-----|-------|
| 400 | `invalid_parameter` | `page=0`, `limit=101`, `min_age=40&max_age=20`, `sort=password` |
| 401 | `missing_token` / `invalid_token` / `token_expired` | нет/неверный/просроченный токен |

---

## 7. Создать пользователя

### POST /users

Требует Bearer-токен.

Тело запроса:

| Поле | Тип | Обязательно | Правила |
|------|-----|-------------|---------|
| `name` | string | да | 2..100 символов |
| `email` | string | да | корректный email, ≤ 254, уникальный |
| `age` | integer | да | 1..150 |

Неизвестные поля запрещены. Тело — ровно один JSON-объект, максимум 1 МиБ.

#### Пример

```bash
curl -X POST http://localhost:8080/users \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name":"Ivan Petrov","email":"ivan.petrov@example.com","age":30}'
```

#### Ответ `201 Created`

Заголовок: `Location: /users/13`

```json
{
  "data": {
    "id": 13,
    "name": "Ivan Petrov",
    "email": "ivan.petrov@example.com",
    "age": 30,
    "created_at": "2026-11-08T15:20:00.123Z",
    "updated_at": "2026-11-08T15:20:00.123Z"
  }
}
```

#### Ошибки

| HTTP | Код | Когда |
|------|-----|-------|
| 400 | `invalid_json` | битый JSON, пустое тело, неверный тип |
| 400 | `unknown_field` | лишнее поле |
| 401 | `missing_token` / `invalid_token` / `token_expired` | нет/неверный/просроченный токен |
| 409 | `email_taken` | email уже есть в базе |
| 413 | `body_too_large` | тело больше 1 МиБ |
| 422 | `validation_failed` | не прошли правила полей |

---

## 8. Получить пользователя по id

### GET /users/{id}

Требует Bearer-токен. `id` — целое положительное число.

#### Ответ `200 OK`

```json
{
  "data": {
    "id": 1,
    "name": "Alice Johnson",
    "email": "alice@example.com",
    "age": 28,
    "created_at": "2026-11-08T15:10:44.350Z",
    "updated_at": "2026-11-08T15:10:44.350Z"
  }
}
```

#### Ошибки

| HTTP | Код | Когда |
|------|-----|-------|
| 400 | `invalid_id` | `id` не число или ≤ 0 |
| 401 | `missing_token` / `invalid_token` / `token_expired` | нет/неверный/просроченный токен |
| 404 | `user_not_found` | пользователя с таким id нет |

---

## 9. Полностью обновить пользователя

### PUT /users/{id}

Требует Bearer-токен. PUT **заменяет** пользователя, поэтому обязательны все
три поля. Правила те же, что у создания.

#### Пример

```bash
curl -X PUT http://localhost:8080/users/1 \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name":"Alice Cooper","email":"alice.cooper@example.com","age":29}'
```

#### Ответ `200 OK`

```json
{
  "data": {
    "id": 1,
    "name": "Alice Cooper",
    "email": "alice.cooper@example.com",
    "age": 29,
    "created_at": "2026-11-08T15:10:44.350Z",
    "updated_at": "2026-11-08T15:21:12.987Z"
  }
}
```

`created_at` не меняется, `updated_at` обновляется.

#### Ошибки

| HTTP | Код | Когда |
|------|-----|-------|
| 400 | `invalid_id` | неверный id |
| 400 | `invalid_json` / `unknown_field` | проблемы с телом |
| 401 | `missing_token` / `invalid_token` / `token_expired` | нет/неверный/просроченный токен |
| 404 | `user_not_found` | нет такого пользователя |
| 409 | `email_taken` | email занят другим пользователем |
| 422 | `validation_failed` | не прошли правила полей |

---

## 10. Удалить пользователя

### DELETE /users/{id}

Требует Bearer-токен.

#### Пример

```bash
curl -i -X DELETE http://localhost:8080/users/1 \
  -H "Authorization: Bearer $TOKEN"
```

#### Ответ `204 No Content`

Тело отсутствует.

#### Ошибки

| HTTP | Код | Когда |
|------|-----|-------|
| 400 | `invalid_id` | неверный id |
| 401 | `missing_token` / `invalid_token` / `token_expired` | нет/неверный/просроченный токен |
| 404 | `user_not_found` | нет такого пользователя (повторное удаление тоже 404) |

---

## 11. Общие ошибки

| HTTP | Код | Описание |
|------|-----|----------|
| 404 | `not_found` | маршрут не существует (`GET /nope`) |
| 405 | `method_not_allowed` | путь есть, метод нет (`PATCH /users/1`); в ответе `Allow` |
| 500 | `internal_error` | непредвиденная ошибка; подробности только в логах |

Пример `401`:

```json
{
  "error": {
    "code": "missing_token",
    "message": "authorization header with a Bearer token is required"
  }
}
```

Пример `422`:

```json
{
  "error": {
    "code": "validation_failed",
    "message": "request body contains invalid fields",
    "details": {
      "email": "email must be a valid email address",
      "age": "age must be between 1 and 150"
    }
  }
}
```

---

## 12. Полный сценарий (PowerShell)

```powershell
$base = "http://localhost:8080"

# 1. Регистрация (или используйте демо-админа admin@example.com / admin123)
$auth = Invoke-RestMethod -Method Post -Uri "$base/auth/register" -ContentType "application/json" `
  -Body (@{ name = "Test User"; email = "test@example.com"; password = "secret123" } | ConvertTo-Json)
$token = $auth.data.token
$headers = @{ Authorization = "Bearer $token" }

# 2. Текущий аккаунт
Invoke-RestMethod -Uri "$base/auth/me" -Headers $headers

# 3. Создать
$new = Invoke-RestMethod -Method Post -Uri "$base/users" -Headers $headers -ContentType "application/json" `
  -Body (@{ name = "Test User"; email = "test.user@example.com"; age = 25 } | ConvertTo-Json)
$id = $new.data.id

# 4. Прочитать
Invoke-RestMethod -Uri "$base/users/$id" -Headers $headers

# 5. Обновить
Invoke-RestMethod -Method Put -Uri "$base/users/$id" -Headers $headers -ContentType "application/json" `
  -Body (@{ name = "Test User 2"; email = "test2@example.com"; age = 26 } | ConvertTo-Json)

# 6. Список с фильтрами
Invoke-RestMethod -Uri "$base/users?name=Test&min_age=20&max_age=30&sort=age&order=desc" -Headers $headers

# 7. Удалить
Invoke-WebRequest -Method Delete -Uri "$base/users/$id" -Headers $headers

# 8. Выйти
Invoke-WebRequest -Method Post -Uri "$base/auth/logout" -Headers $headers
```
