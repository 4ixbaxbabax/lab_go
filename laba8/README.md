# Лабораторная работа №8 — REST API для управления пользователями

Полноценный REST API на **Go** с базой данных **SQLite**, валидацией, централизованной
обработкой ошибок, пагинацией/фильтрацией, тестами и документацией.

> Проект не требует PostgreSQL/MongoDB и не требует установки СУБД: SQLite —
> это обычный файл базы данных, а драйвер `modernc.org/sqlite` написан на чистом Go
> (CGO не нужен). Запускается одной командой на Windows, Linux и macOS.

---

## 1. Быстрый старт

Требуется только **Go 1.26+** (столько требует драйвер SQLite; в проекте
используется маршрутизация `GET /users/{id}` из Go 1.22, проверено на Go 1.27).

```powershell
# из папки проекта
go mod download
go run ./cmd/server -seed
```

Сервер поднимется на `http://localhost:8080`, создаст файл базы `users.db`
и (флаг `-seed`) добавит 12 демо-пользователей.

Проверка:

```powershell
curl.exe http://localhost:8080/health
# {"status":"ok"}

curl.exe "http://localhost:8080/users?limit=3"
```

Другие способы запуска:

```powershell
go build -o bin/server.exe ./cmd/server   # собрать бинарник
.\bin\server.exe -addr :8080 -db users.db -seed

# или через переменные окружения
$env:ADDR=":8080"; $env:DB_PATH="users.db"; $env:SEED="true"; go run ./cmd/server
```

### Настройки

| Флаг     | Переменная | По умолчанию | Что делает                          |
|----------|------------|--------------|-------------------------------------|
| `-addr`  | `ADDR`     | `:8080`      | адрес и порт HTTP-сервера            |
| `-db`    | `DB_PATH`  | `users.db`   | путь к файлу базы SQLite             |
| `-seed`  | `SEED`     | `false`      | добавить демо-данные, если база пуста |

Флаги имеют приоритет над переменными окружения.

---

## 2. Структура проекта

```
laba8/
├── cmd/server/main.go              # точка входа: конфиг, БД, HTTP-сервер, graceful shutdown
├── internal/
│   ├── api/                        # HTTP-слой
│   │   ├── server.go               # Server + все маршруты (router)
│   │   ├── handlers.go             # обработчики GET/POST/PUT/DELETE /users
│   │   ├── query.go                # разбор и проверка query-параметров (пагинация, фильтры)
│   │   ├── decode.go               # строгое чтение JSON (лимит размера, неизвестные поля)
│   │   ├── errors.go               # ЦЕНТРАЛИЗОВАННАЯ обработка ошибок -> JSON
│   │   ├── response.go             # единый формат успешных ответов
│   │   ├── middleware.go           # request-id, логирование, recovery (защита от panic)
│   │   └── api_test.go             # тесты всех маршрутов (httptest + реальная SQLite)
│   ├── config/config.go            # флаги и переменные окружения
│   ├── model/user.go               # структуры User, CreateUserInput, UpdateUserInput
│   ├── store/
│   │   ├── store.go                # интерфейс UserStore + ошибки ErrNotFound/ErrEmailTaken
│   │   ├── sqlite.go               # реализация на SQLite, SQL-запросы, миграции
│   │   ├── migrations/001_init.sql # схема таблицы users
│   │   └── sqlite_test.go          # тесты слоя БД
│   └── validation/
│       ├── validation.go           # правила проверки данных
│       └── validation_test.go      # юнит-тесты правил
├── docs/openapi.yaml               # машинно-читаемая спецификация OpenAPI 3.0
├── API.md                          # подробная документация всех маршрутов
├── Makefile                        # короткие команды (run/test/cover/...)
├── go.mod / go.sum
└── README.md                       # этот файл
```

### Кто за что отвечает (слои)

```
HTTP-запрос
   │
   ▼
middleware (request-id → логирование → recovery)
   │
   ▼
router (ServeMux): GET /users, POST /users, GET /users/{id}, ...
   │
   ▼
handler (internal/api): читает JSON/query, вызывает валидацию и store
   │            │
   │            ├── validation (internal/validation) — правила полей
   │            ▼
   │        store.UserStore (интерфейс)
   │            │
   │            ▼
   │        SQLiteStore (internal/store) — SQL, БД
   ▼
JSON-ответ (успех — data/pagination, ошибка — error)
```

Такое разделение — главная идея лабораторной: **HTTP-слой не знает SQL**, а **слой БД
не знает про HTTP**. Поэтому SQLite можно заменить на PostgreSQL, не трогая обработчики.

---

## 3. Маршруты

| Метод  | Путь          | Назначение                          | Успех |
|--------|---------------|-------------------------------------|-------|
| GET    | `/health`     | проверка живости                    | 200   |
| GET    | `/users`      | список с пагинацией, фильтрами, сортировкой | 200 |
| POST   | `/users`      | создать пользователя                | 201 + `Location` |
| GET    | `/users/{id}` | получить одного пользователя        | 200   |
| PUT    | `/users/{id}` | полностью обновить пользователя     | 200   |
| DELETE | `/users/{id}` | удалить пользователя                | 204   |

Примеры (curl для Windows; в PowerShell вместо `curl.exe` можно использовать `Invoke-RestMethod`):

```powershell
# создать
curl.exe -i -X POST http://localhost:8080/users `
  -H "Content-Type: application/json" `
  -d '{"name":"Ivan Petrov","email":"ivan.petrov@example.com","age":30}'

# получить одного
curl.exe http://localhost:8080/users/1

# список: 2-я страница по 5, сортировка по возрасту по убыванию
curl.exe "http://localhost:8080/users?page=2&limit=5&sort=age&order=desc"

# фильтры: имя содержит "ali", возраст 20..40
curl.exe "http://localhost:8080/users?name=ali&min_age=20&max_age=40"

# обновить (PUT заменяет все поля, нужны все три)
curl.exe -X PUT http://localhost:8080/users/1 `
  -H "Content-Type: application/json" `
  -d '{"name":"Ivan S. Petrov","email":"ivan@example.com","age":31}'

# удалить
curl.exe -i -X DELETE http://localhost:8080/users/1
```

> В PowerShell встроенный `curl` — это алиас `Invoke-WebRequest`, поэтому примеры
> вызывают `curl.exe` (настоящий curl в Windows 10/11). Обратная кавычка `` ` `` —
> перенос строки в PowerShell. Варианты через `Invoke-RestMethod` есть в [API.md](API.md).

---

## 4. Пагинация, фильтрация, сортировка

Параметры `GET /users`:

| Параметр  | Тип | По умолчанию | Описание |
|-----------|-----|--------------|----------|
| `page`    | int | `1`          | номер страницы, ≥ 1 |
| `limit`   | int | `10`         | размер страницы, 1..100 |
| `name`    | строка | —        | подстрока имени (`LIKE %...%`, регистр не важен для латиницы) |
| `email`   | строка | —        | подстрока email |
| `age`     | int | —            | точный возраст (0..150) |
| `min_age` | int | —            | возраст ≥ значения |
| `max_age` | int | —            | возраст ≤ значения |
| `sort`    | строка | `id`      | `id`, `name`, `email`, `age`, `created_at` |
| `order`   | строка | `asc`     | `asc` или `desc` |

Ответ всегда содержит блок `pagination`:

```json
{
  "data": [
    {
      "id": 1,
      "name": "Alice Johnson",
      "email": "alice@example.com",
      "age": 28,
      "created_at": "2026-11-08T15:10:44.35Z",
      "updated_at": "2026-11-08T15:10:44.35Z"
    }
  ],
  "pagination": {
    "page": 1,
    "limit": 10,
    "total": 12,
    "total_pages": 2
  }
}
```

Важно для безопасности: значения фильтров передаются в SQL **параметрами** (`?`),
а имя колонки для сортировки берётся только из белого списка. Поэтому SQL-инъекция
через `name`, `sort` и т. п. невозможна.

---

## 5. Ошибки и валидация

Все ошибки имеют один формат:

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

| Код | HTTP | Когда возникает |
|-----|------|-----------------|
| `invalid_json` | 400 | тело не JSON, пустое, неверный тип поля, «мусор» после объекта |
| `unknown_field` | 400 | в JSON есть поле, которого нет в модели |
| `body_too_large` | 413 | тело больше 1 МиБ |
| `invalid_id` | 400 | `id` не целое положительное число |
| `invalid_parameter` | 400 | плохой query-параметр (например, `page=0`, `sort=password`) |
| `validation_failed` | 422 | не прошла проверка полей (имя, email, возраст) |
| `user_not_found` | 404 | пользователя с таким `id` нет |
| `not_found` | 404 | такого маршрута нет |
| `email_taken` | 409 | email уже занят (ограничение UNIQUE в БД) |
| `method_not_allowed` | 405 | путь есть, метод нет (например, `DELETE /users`) |
| `internal_error` | 500 | непредвиденная ошибка (подробности только в логе) |

Правила валидации (`internal/validation/validation.go`):

| Поле | Правило |
|------|---------|
| `name` | обязательно, 2..100 символов (Unicode), пробелы по краям обрезаются |
| `email` | обязателен, ≤ 254 символов, формат `name@domain.tld`, приводится к нижнему регистру, уникален |
| `age` | целое число от 1 до 150 |

Валидируются и `POST`, и `PUT` (PUT — полная замена, поэтому все поля обязательны).

---

## 6. Тесты

```powershell
go test ./...                 # все тесты
go test ./... -v              # подробно
go test ./... -cover          # покрытие
go test ./internal/api -run TestCreateUser -v
```

Текущее покрытие (для справки): `internal/api` — 91%, `internal/store` — 84%.

Что проверяется:

- `internal/api/api_test.go` — **каждый маршрут** через настоящий HTTP (`httptest`)
  и настоящую временную БД:
  - создание: успех, обрезка пробелов, `Location`, все варианты невалидных данных,
    неизвестные поля, битый JSON, дубликат email;
  - чтение: найден / не найден / неверный id;
  - обновление: успех, сохранение `created_at`, 404, 422, 409;
  - удаление: 204 + пустое тело, повторное удаление 404, неверный id 400;
  - список: страницы, границы, фильтры по имени/возрасту, сортировка, пустой список,
    некорректные параметры;
  - 404/405, заголовок `X-Request-ID`.
- `internal/store/sqlite_test.go` — слой БД: уникальность email, обновление,
  удаление, фильтры, экранирование `%`, пагинация, повторное открытие БД (миграции).
- `internal/validation/validation_test.go` — юнит-тесты правил и нормализации.

---

## 7. Где что находится по пунктам задания

| Пункт задания | Где реализовано |
|---------------|-----------------|
| 1. Базовый REST API (5 маршрутов) | `internal/api/server.go` (маршруты), `internal/api/handlers.go` (обработчики) |
| 2. Подключение БД | `internal/store/sqlite.go` (SQLite + миграции), схема в `internal/store/migrations/001_init.sql` |
| 3. Централизованная обработка ошибок | `internal/api/errors.go` (`handleError`), middleware recovery в `internal/api/middleware.go` |
| 3. Валидация | `internal/validation/validation.go`, вызов из обработчиков |
| 4. Пагинация и фильтрация | `internal/api/query.go` (разбор параметров), `internal/store/sqlite.go` (`buildFilters`, `List`) |
| 5. Тесты | `internal/api/api_test.go`, `internal/store/sqlite_test.go`, `internal/validation/validation_test.go` |
| 6. Документация | `README.md`, `API.md`, `docs/openapi.yaml` |

---

## 8. Что происходит при запросе (пошагово)

Разберём `POST /users` с телом `{"name":"Ivan","email":"ivan@example.com","age":30}`:

1. **Сеть.** `http.Server` из `cmd/server/main.go` принимает соединение и передаёт
   запрос в `api.New(...).Handler()`.
2. **Middleware** (по порядку):
   - `withRequestID` — кладёт id запроса в контекст и заголовок `X-Request-ID`;
   - `withLogging` — засекает время, запоминает статус ответа, пишет строку в лог;
   - `withRecovery` — если ниже кто-то запаникует, вернёт JSON 500, а не оборвёт соединение.
3. **Router.** `http.ServeMux` сопоставляет метод и путь с шаблоном `POST /users`
   и вызывает `createUser`.
4. **Handler** (`createUser`):
   - `decodeJSON` читает тело: лимит 1 МиБ, запрет неизвестных полей, проверка,
     что после объекта ничего нет;
   - `validation.NormalizeCreate` обрезает пробелы и приводит email к нижнему регистру;
   - `validation.ValidateCreate` возвращает карту ошибок по полям (если есть);
   - создаётся `model.User` и вызывается `store.Create`.
5. **Store** (`SQLiteStore.Create`) выполняет `INSERT` с параметрами, получает
   `LastInsertId`, заполняет `ID`, `CreatedAt`, `UpdatedAt`. Если БД сообщает
   о нарушении `UNIQUE(email)`, возвращается `store.ErrEmailTaken`.
6. **Ответ.** Успех — `201` + `Location: /users/13` + `{"data":{...}}`.
   Любая ошибка — `handleError`, который превращает её в единый JSON с кодом,
   сообщением и деталями. Внутренние ошибки БД логируются, но клиенту не показываются.

Похожим образом работают остальные маршруты. `GET /users` дополнительно вызывает
`parseListParams` (проверка и значения по умолчанию) и `store.List`, который делает
`SELECT COUNT(*)` для `total` и `SELECT ... LIMIT ? OFFSET ?` для страницы.

---

## 9. Как заменить SQLite на PostgreSQL

Благодаря интерфейсу `store.UserStore` нужно:

1. Добавить драйвер `github.com/jackc/pgx/v5` и открыть `*sql.DB` с DSN PostgreSQL.
2. Написать `PostgresStore` с теми же пятью методами (`Create`, `GetByID`, `List`,
   `Update`, `Delete`) и PostgreSQL-схемой (`SERIAL`/`GENERATED ALWAYS AS IDENTITY`,
   `TIMESTAMPTZ`, `UNIQUE(email)`).
3. В `main.go` заменить `store.OpenSQLite(...)` на `store.OpenPostgres(...)`.

HTTP-слой, валидация, тесты API и документация при этом не меняются — они работают
с интерфейсом, а не с конкретной СУБД.

---

## 10. Частые вопросы

**Порт занят.** Запустите на другом порту: `go run ./cmd/server -addr :8081`.

**Хочу начать с чистой базы.** Остановите сервер и удалите `users.db`
(а также `users.db-wal` и `users.db-shm`, если есть).

**Где посмотреть SQL-схему?** `internal/store/migrations/001_init.sql`.

**Почему PUT, а не PATCH?** По заданию нужен PUT. PUT по стандарту — полная замена
ресурса, поэтому все поля обязательны. PATCH (частичное обновление) можно добавить
аналогично, если потребуется.

**Как посмотреть логи?** Они пишутся в stdout в формате `slog` (key=value):
метод, путь, статус, время выполнения, request id.

**Есть ли CORS?** Нет: API предполагается вызывать с curl/Postman/бэкенда.
Для браузерного фронтенда добавьте middleware с заголовками `Access-Control-Allow-*`.
