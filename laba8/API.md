# Документация API

Базовый URL: `http://localhost:8080`

Все ответы — JSON в кодировке UTF-8.

- Успешный одиночный ресурс: `{"data": {...}}`
- Успешный список: `{"data": [...], "pagination": {...}}`
- Ошибка: `{"error": {"code": "...", "message": "...", "details": {...}}}`

Общие заголовки ответа:

| Заголовок | Описание |
|-----------|----------|
| `Content-Type` | `application/json; charset=utf-8` (кроме 204) |
| `X-Request-ID` | id запроса (клиент может передать свой, он будет возвращён) |
| `Location` | адрес созданного ресурса (только `POST /users`) |
| `Allow` | допустимые методы (только 405) |

---

## 1. Проверка живости

### GET /health

Ответ `200 OK`:

```json
{"status":"ok"}
```

---

## 2. Получить список пользователей

### GET /users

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

#### Пример запроса

```
GET /users?page=1&limit=2&name=ali&min_age=20&max_age=40&sort=age&order=desc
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
    },
    {
      "id": 7,
      "name": "Elena Smirnova",
      "email": "elena@example.com",
      "age": 27,
      "created_at": "2026-11-08T15:10:44.351Z",
      "updated_at": "2026-11-08T15:10:44.351Z"
    }
  ],
  "pagination": {
    "page": 1,
    "limit": 2,
    "total": 2,
    "total_pages": 1
  }
}
```

Пустая база:

```json
{"data":[],"pagination":{"page":1,"limit":10,"total":0,"total_pages":0}}
```

#### Ошибки

| HTTP | Код | Пример причины |
|------|-----|----------------|
| 400 | `invalid_parameter` | `page=0`, `limit=101`, `min_age=40&max_age=20`, `sort=password` |

---

## 3. Создать пользователя

### POST /users

Тело запроса:

| Поле | Тип | Обязательно | Правила |
|------|-----|-------------|---------|
| `name` | string | да | 2..100 символов, пробелы по краям обрезаются |
| `email` | string | да | корректный email, ≤ 254 символов, уникальный, приводится к нижнему регистру |
| `age` | integer | да | 1..150 |

Неизвестные поля запрещены. Тело — ровно один JSON-объект, максимум 1 МиБ.

#### Пример

```bash
curl -X POST http://localhost:8080/users \
  -H "Content-Type: application/json" \
  -d '{"name":"Ivan Petrov","email":"ivan.petrov@example.com","age":30}'
```

PowerShell:

```powershell
$body = @{ name = "Ivan Petrov"; email = "ivan.petrov@example.com"; age = 30 } | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri http://localhost:8080/users `
  -ContentType "application/json" -Body $body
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
| 400 | `invalid_json` | битый JSON, пустое тело, неверный тип, несколько объектов |
| 400 | `unknown_field` | лишнее поле, например `"role":"admin"` |
| 413 | `body_too_large` | тело больше 1 МиБ |
| 422 | `validation_failed` | не прошли правила полей |
| 409 | `email_taken` | email уже есть в базе |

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

## 4. Получить пользователя по id

### GET /users/{id}

`id` — целое положительное число.

#### Пример

```bash
curl http://localhost:8080/users/1
```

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
| 400 | `invalid_id` | `id` не число или ≤ 0 (`/users/abc`, `/users/0`) |
| 404 | `user_not_found` | пользователя с таким id нет |

---

## 5. Полностью обновить пользователя

### PUT /users/{id}

PUT **заменяет** пользователя, поэтому обязательны все три поля.
Правила те же, что у создания. Если email принадлежит другому пользователю — `409`.

#### Пример

```bash
curl -X PUT http://localhost:8080/users/1 \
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
| 422 | `validation_failed` | не прошли правила полей |
| 404 | `user_not_found` | нет такого пользователя |
| 409 | `email_taken` | email занят другим пользователем |

---

## 6. Удалить пользователя

### DELETE /users/{id}

#### Пример

```bash
curl -i -X DELETE http://localhost:8080/users/1
```

#### Ответ `204 No Content`

Тело отсутствует.

#### Ошибки

| HTTP | Код | Когда |
|------|-----|-------|
| 400 | `invalid_id` | неверный id |
| 404 | `user_not_found` | нет такого пользователя (повторное удаление тоже 404) |

---

## 7. Общие ошибки

| HTTP | Код | Описание |
|------|-----|----------|
| 404 | `not_found` | маршрут не существует (`GET /nope`) |
| 405 | `method_not_allowed` | путь есть, метод нет (`DELETE /users`, `PATCH /users/1`); в ответе заголовок `Allow` |
| 500 | `internal_error` | непредвиденная ошибка; подробности только в логах сервера |

Пример `405`:

```
HTTP/1.1 405 Method Not Allowed
Allow: GET, HEAD, POST
Content-Type: application/json; charset=utf-8

{"error":{"code":"method_not_allowed","message":"DELETE is not allowed for this route"}}
```

---

## 8. Полный сценарий (PowerShell)

```powershell
$base = "http://localhost:8080"

# 1. Создать
$new = Invoke-RestMethod -Method Post -Uri "$base/users" -ContentType "application/json" `
  -Body (@{ name = "Test User"; email = "test@example.com"; age = 25 } | ConvertTo-Json)
$id = $new.data.id

# 2. Прочитать
Invoke-RestMethod -Uri "$base/users/$id"

# 3. Обновить
Invoke-RestMethod -Method Put -Uri "$base/users/$id" -ContentType "application/json" `
  -Body (@{ name = "Test User 2"; email = "test2@example.com"; age = 26 } | ConvertTo-Json)

# 4. Список с фильтрами
Invoke-RestMethod -Uri "$base/users?name=Test&min_age=20&max_age=30&sort=age&order=desc"

# 5. Удалить
Invoke-WebRequest -Method Delete -Uri "$base/users/$id"
```
