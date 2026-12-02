package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"laba10/internal/client"
	"laba10/internal/model"
)

func main() {
	var (
		baseURL     = flag.String("url", env("LABA10_URL", "http://localhost:8080"), "server base URL")
		sessionPath = flag.String("session", env("LABA10_SESSION", ".laba10-session.json"), "path to the token/session file")
		timeout     = flag.Duration("timeout", 15*time.Second, "HTTP request timeout")
		simulate    = flag.Int("simulate", 0, "run N concurrent clients, then exit (concurrency demo)")
		cookieAuth  = flag.Bool("cookie", envBool("LABA10_COOKIE", false), "use the HttpOnly session cookie + CSRF header instead of Bearer tokens")
	)
	flag.Parse()

	if *simulate > 0 {
		os.Exit(runSimulation(*baseURL, *simulate, *timeout))
	}

	c := client.New(*baseURL,
		client.WithSessionFile(*sessionPath),
		client.WithTimeout(*timeout),
		client.WithCookieAuth(*cookieAuth),
	)

	app := &app{
		c:   c,
		in:  bufio.NewReader(os.Stdin),
		out: os.Stdout,
	}

	if err := c.LoadSession(); err != nil {
		if errors.Is(err, client.ErrSessionExpired) {
			app.printf("Сохранённая сессия истекла — требуется повторный вход.\n")
		} else {
			app.printf("Не удалось загрузить сессию: %v\n", err)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := app.run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		os.Exit(1)
	}
}

type app struct {
	c   *client.Client
	in  *bufio.Reader
	out io.Writer
}

func (a *app) run(ctx context.Context) error {
	a.printBanner()

	for {
		a.printMenu()
		choice, ok := a.readLine("Пункт меню")
		if !ok {
			a.printf("\nВвод завершён. До встречи!\n")
			return nil
		}

		switch strings.ToLower(strings.TrimSpace(choice)) {
		case "0", "q", "quit", "exit":
			a.printf("До встречи!\n")
			return nil
		case "1":
			a.health(ctx)
		case "2":
			a.register(ctx)
		case "3":
			a.login(ctx)
		case "4":
			a.me(ctx)
		case "5":
			a.logout(ctx)
		case "6":
			a.listUsers(ctx)
		case "7":
			a.getUser(ctx)
		case "8":
			a.createUser(ctx)
		case "9":
			a.updateUser(ctx)
		case "10":
			a.deleteUser(ctx)
		case "11":
			a.listAccounts(ctx)
		case "12":
			a.adminStats(ctx)
		case "13":
			a.refreshCSRF(ctx)
		case "14":
			a.listSessions(ctx)
		case "15":
			a.revokeOtherSessions(ctx)
		default:
			a.printf("Неизвестный пункт %q. Введите число от 0 до 15.\n", choice)
		}
	}
}

func (a *app) printBanner() {
	a.printf("==============================================\n")
	a.printf(" Лабораторная работа №10 — клиент REST API\n")
	a.printf(" JWT + RBAC + сессии + CSRF\n")
	a.printf(" Сервер: %s\n", a.c.BaseURL())
	a.printf(" Сессия: %s\n", a.c.SessionPath())
	mode := "Bearer JWT"
	if a.c.CookieAuth() {
		mode = "cookie + X-CSRF-Token"
	}
	a.printf(" Режим:  %s\n", mode)
	a.printf("==============================================\n")
}

func (a *app) printMenu() {
	status := "не авторизован"
	if acc := a.c.Account(); acc != nil && a.c.IsAuthenticated() {
		status = fmt.Sprintf("%s <%s>, роль %s", acc.Name, acc.Email, acc.Role)
	} else if a.c.Token() != "" {
		status = "сессия истекла"
	}

	a.printf("\n--- МЕНЮ --- [%s]\n", status)
	a.printf(" 1. Проверить сервер                 GET    /health\n")
	a.printf(" 2. Зарегистрироваться               POST   /auth/register\n")
	a.printf(" 3. Войти                            POST   /auth/login\n")
	a.printf(" 4. Текущий пользователь             GET    /auth/me\n")
	a.printf(" 5. Выйти                            POST   /auth/logout\n")
	a.printf(" 6. Список пользователей             GET    /users\n")
	a.printf(" 7. Найти пользователя по id         GET    /users/{id}\n")
	a.printf(" 8. Добавить пользователя (admin)    POST   /users\n")
	a.printf(" 9. Обновить пользователя (admin)    PUT    /users/{id}\n")
	a.printf("10. Удалить пользователя (admin)     DELETE /users/{id}\n")
	a.printf("11. Список аккаунтов (admin)         GET    /admin/accounts\n")
	a.printf("12. Статистика (admin)               GET    /admin/stats\n")
	a.printf("13. Обновить CSRF-токен              GET    /auth/csrf\n")
	a.printf("14. Активные сессии                 GET    /auth/sessions\n")
	a.printf("15. Завершить другие сессии         DELETE /auth/sessions\n")
	a.printf(" 0. Выход\n")
}

func (a *app) health(ctx context.Context) {
	status, err := a.c.Health(ctx)
	if err != nil {
		a.printError(err)
		return
	}
	a.printf("Сервер доступен. Статус: %s\n", status)
}

func (a *app) register(ctx context.Context) {
	name, ok := a.askRequired("Имя")
	if !ok {
		return
	}
	email, ok := a.askRequired("Email")
	if !ok {
		return
	}
	password, ok := a.askPassword()
	if !ok {
		return
	}
	confirm, ok := a.askPassword("Повторите пароль")
	if !ok {
		return
	}
	if password != confirm {
		a.printf("Пароли не совпадают.\n")
		return
	}

	result, err := a.c.Register(ctx, model.RegisterInput{
		Name:     name,
		Email:    email,
		Password: password,
	})
	if result != nil {
		a.printAuthResult(result)
	}
	if err != nil {
		a.printError(err)
	}
}

func (a *app) login(ctx context.Context) {
	email, ok := a.askRequired("Email")
	if !ok {
		return
	}
	password, ok := a.askPassword()
	if !ok {
		return
	}

	result, err := a.c.Login(ctx, model.LoginInput{Email: email, Password: password})
	if result != nil {
		a.printAuthResult(result)
	}
	if err != nil {
		a.printError(err)
	}
}

func (a *app) me(ctx context.Context) {
	account, err := a.c.Me(ctx)
	if err != nil {
		a.printError(err)
		return
	}
	a.printAccount(account)
	a.printf("Токен действует до: %s\n", formatTime(a.c.ExpiresAt()))
}

func (a *app) logout(ctx context.Context) {
	if err := a.c.Logout(ctx); err != nil {
		a.printError(err)
		return
	}
	a.printf("Вы вышли из системы, токен отозван.\n")
}

func (a *app) listUsers(ctx context.Context) {
	page, ok := a.askInt("Страница", 1)
	if !ok {
		return
	}
	limit, ok := a.askInt("Размер страницы (1-100)", 10)
	if !ok {
		return
	}
	name, ok := a.readLine("Фильтр по имени (Enter — без фильтра): ")
	if !ok {
		return
	}
	email, ok := a.readLine("Фильтр по email (Enter — без фильтра): ")
	if !ok {
		return
	}
	minAge, ok := a.askOptionalInt("Минимальный возраст")
	if !ok {
		return
	}
	maxAge, ok := a.askOptionalInt("Максимальный возраст")
	if !ok {
		return
	}
	sortBy, ok := a.askChoice("Сортировка", []string{"id", "name", "email", "age", "created_at"}, "id")
	if !ok {
		return
	}
	order, ok := a.askChoice("Порядок", []string{"asc", "desc"}, "asc")
	if !ok {
		return
	}

	users, p, err := a.c.ListUsers(ctx, client.ListOptions{
		Page:   page,
		Limit:  limit,
		Name:   strings.TrimSpace(name),
		Email:  strings.TrimSpace(email),
		MinAge: minAge,
		MaxAge: maxAge,
		Sort:   sortBy,
		Order:  order,
	})
	if err != nil {
		a.printError(err)
		return
	}

	if len(users) == 0 {
		a.printf("Пользователи не найдены.\n")
	} else {
		a.printUsers(users)
	}
	a.printf("Страница %d из %d, всего записей: %d, на странице: %d\n",
		p.Page, max(p.TotalPages, 1), p.Total, p.Limit)
}

func (a *app) getUser(ctx context.Context) {
	id, ok := a.askID("ID пользователя")
	if !ok {
		return
	}
	u, err := a.c.GetUser(ctx, id)
	if err != nil {
		a.printError(err)
		return
	}
	a.printUser(*u)
}

func (a *app) createUser(ctx context.Context) {
	name, ok := a.askRequired("Имя")
	if !ok {
		return
	}
	email, ok := a.askRequired("Email")
	if !ok {
		return
	}
	age, ok := a.askInt("Возраст (1-150)", 0)
	if !ok {
		return
	}

	u, err := a.c.CreateUser(ctx, model.CreateUserInput{Name: name, Email: email, Age: age})
	if err != nil {
		a.printError(err)
		return
	}
	a.printf("Пользователь создан.\n")
	a.printUser(*u)
}

func (a *app) updateUser(ctx context.Context) {
	id, ok := a.askID("ID пользователя")
	if !ok {
		return
	}

	current, err := a.c.GetUser(ctx, id)
	if err != nil {
		a.printError(err)
		return
	}
	a.printf("Текущие данные:\n")
	a.printUser(*current)

	name, ok := a.askStringDefault("Новое имя", current.Name)
	if !ok {
		return
	}
	email, ok := a.askStringDefault("Новый email", current.Email)
	if !ok {
		return
	}
	age, ok := a.askInt("Новый возраст", current.Age)
	if !ok {
		return
	}

	u, err := a.c.UpdateUser(ctx, id, model.UpdateUserInput{Name: name, Email: email, Age: age})
	if err != nil {
		a.printError(err)
		return
	}
	a.printf("Пользователь обновлён.\n")
	a.printUser(*u)
}

func (a *app) deleteUser(ctx context.Context) {
	id, ok := a.askID("ID пользователя")
	if !ok {
		return
	}

	u, err := a.c.GetUser(ctx, id)
	if err != nil {
		a.printError(err)
		return
	}
	a.printf("Будет удалён:\n")
	a.printUser(*u)

	answer, ok := a.readLine("Подтвердить удаление? (y/N): ")
	if !ok {
		return
	}
	if !strings.EqualFold(strings.TrimSpace(answer), "y") &&
		!strings.EqualFold(strings.TrimSpace(answer), "yes") &&
		!strings.EqualFold(strings.TrimSpace(answer), "д") {
		a.printf("Удаление отменено.\n")
		return
	}

	if err := a.c.DeleteUser(ctx, id); err != nil {
		a.printError(err)
		return
	}
	a.printf("Пользователь #%d удалён.\n", id)
}

func (a *app) listAccounts(ctx context.Context) {
	accounts, err := a.c.ListAccounts(ctx)
	if err != nil {
		a.printError(err)
		return
	}
	if len(accounts) == 0 {
		a.printf("Аккаунтов нет.\n")
		return
	}
	headers := []string{"ID", "ИМЯ", "EMAIL", "РОЛЬ", "СОЗДАН"}
	rows := make([][]string, 0, len(accounts))
	for _, account := range accounts {
		rows = append(rows, []string{
			strconv.FormatInt(account.ID, 10),
			account.Name,
			account.Email,
			account.Role,
			formatTime(account.CreatedAt),
		})
	}
	a.printTable(headers, rows)
}

func (a *app) adminStats(ctx context.Context) {
	stats, err := a.c.AdminStats(ctx)
	if err != nil {
		a.printError(err)
		return
	}
	a.printf("Аккаунтов:        %d\n", stats.Accounts)
	a.printf("Администраторов:  %d\n", stats.Admins)
	a.printf("Пользователей:    %d\n", stats.RegularUsers)
	a.printf("Записей users:    %d\n", stats.Users)
	a.printf("Сформировано:     %s\n", stats.GeneratedAt)
}

func (a *app) refreshCSRF(ctx context.Context) {
	token, err := a.c.RefreshCSRF(ctx)
	if err != nil {
		a.printError(err)
		return
	}
	a.printf("CSRF-токен обновлён: %s\n", maskToken(token))
	a.printf("Он хранится в cookie laba10_csrf и отправляется в заголовке X-CSRF-Token.\n")
}

func (a *app) listSessions(ctx context.Context) {
	sessions, err := a.c.ListSessions(ctx)
	if err != nil {
		a.printError(err)
		return
	}
	if len(sessions) == 0 {
		a.printf("Активных сессий нет.\n")
		return
	}
	headers := []string{"ТЕКУЩАЯ", "СОЗДАНА", "ПОСЛЕДНЯЯ АКТИВНОСТЬ", "ИСТЕКАЕТ"}
	rows := make([][]string, 0, len(sessions))
	for _, session := range sessions {
		current := ""
		if session.Current {
			current = "да"
		}
		rows = append(rows, []string{
			current,
			formatTime(session.CreatedAt),
			formatTime(session.LastUsedAt),
			formatTime(session.ExpiresAt),
		})
	}
	a.printTable(headers, rows)
}

func (a *app) revokeOtherSessions(ctx context.Context) {
	answer, ok := a.readLine("Завершить все сессии, кроме текущей? (y/N): ")
	if !ok {
		return
	}
	if !strings.EqualFold(strings.TrimSpace(answer), "y") &&
		!strings.EqualFold(strings.TrimSpace(answer), "yes") &&
		!strings.EqualFold(strings.TrimSpace(answer), "д") {
		a.printf("Отменено.\n")
		return
	}

	revoked, err := a.c.RevokeOtherSessions(ctx)
	if err != nil {
		a.printError(err)
		return
	}
	a.printf("Завершено сессий: %d. Текущая сессия сохранена.\n", revoked)
}

func (a *app) readLine(prompt string) (string, bool) {
	a.printf("%s: ", prompt)
	line, err := a.in.ReadString('\n')
	if err != nil {
		if errors.Is(err, io.EOF) && line != "" {
			return strings.TrimSpace(line), true
		}
		return "", false
	}
	return strings.TrimSpace(line), true
}

func (a *app) askRequired(prompt string) (string, bool) {
	for {
		value, ok := a.readLine(prompt)
		if !ok {
			return "", false
		}
		if value != "" {
			return value, true
		}
		a.printf("Поле не может быть пустым.\n")
	}
}

func (a *app) askPassword(prompt ...string) (string, bool) {
	label := "Пароль (минимум 8 символов, ввод отображается)"
	if len(prompt) > 0 {
		label = prompt[0]
	}
	for {
		value, ok := a.readLine(label)
		if !ok {
			return "", false
		}
		if value != "" {
			return value, true
		}
		a.printf("Пароль не может быть пустым.\n")
	}
}

func (a *app) askInt(prompt string, def int) (int, bool) {
	raw, ok := a.readLine(fmt.Sprintf("%s [%d]", prompt, def))
	if !ok {
		return 0, false
	}
	if raw == "" {
		return def, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		a.printf("Ожидается целое число.\n")
		return 0, false
	}
	return n, true
}

func (a *app) askOptionalInt(prompt string) (*int, bool) {
	raw, ok := a.readLine(prompt + " (Enter — без фильтра)")
	if !ok {
		return nil, false
	}
	if raw == "" {
		return nil, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		a.printf("Ожидается неотрицательное целое число.\n")
		return nil, false
	}
	return &n, true
}

func (a *app) askID(prompt string) (int64, bool) {
	raw, ok := a.readLine(prompt)
	if !ok {
		return 0, false
	}
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		a.printf("ID должен быть положительным целым числом.\n")
		return 0, false
	}
	return id, true
}

func (a *app) askStringDefault(prompt, def string) (string, bool) {
	raw, ok := a.readLine(fmt.Sprintf("%s [%s]", prompt, def))
	if !ok {
		return "", false
	}
	if raw == "" {
		return def, true
	}
	return raw, true
}

func (a *app) askChoice(prompt string, allowed []string, def string) (string, bool) {
	for {
		raw, ok := a.readLine(fmt.Sprintf("%s (%s) [%s]",
			prompt, strings.Join(allowed, "/"), def))
		if !ok {
			return "", false
		}
		raw = strings.ToLower(strings.TrimSpace(raw))
		if raw == "" {
			return def, true
		}
		for _, value := range allowed {
			if raw == value {
				return raw, true
			}
		}
		a.printf("Допустимые значения: %s.\n", strings.Join(allowed, ", "))
	}
}

func (a *app) printf(format string, args ...any) {
	fmt.Fprintf(a.out, format, args...)
}

func (a *app) printAuthResult(result *model.AuthResult) {
	a.printf("\nВход выполнен.\n")
	a.printf("Токен (JWT): %s\n", maskToken(result.Token))
	a.printf("Тип: %s\n", result.TokenType)
	a.printf("Действует до: %s\n", formatTime(result.ExpiresAt))
	if result.CSRFToken != "" {
		a.printf("CSRF-токен: %s\n", maskToken(result.CSRFToken))
	}
	a.printAccount(result.Account)
	if a.c.CookieAuth() {
		a.printf("Сессия хранится в HttpOnly cookie; CSRF-токен — в cookie laba10_csrf.\n")
	} else {
		a.printf("Токен сохранён в %s и отправляется в заголовке Authorization: Bearer.\n", a.c.SessionPath())
	}
}

func (a *app) printAccount(account *model.Account) {
	if account == nil {
		return
	}
	a.printf("Аккаунт:\n")
	a.printf("  ID:     %d\n", account.ID)
	a.printf("  Имя:    %s\n", account.Name)
	a.printf("  Email:  %s\n", account.Email)
	a.printf("  Роль:   %s\n", account.Role)
}

func (a *app) printUser(u model.User) {
	a.printf("  ID:        %d\n", u.ID)
	a.printf("  Имя:       %s\n", u.Name)
	a.printf("  Email:     %s\n", u.Email)
	a.printf("  Возраст:   %d\n", u.Age)
	a.printf("  Создан:    %s\n", formatTime(u.CreatedAt))
	a.printf("  Обновлён:  %s\n", formatTime(u.UpdatedAt))
}

func (a *app) printUsers(users []model.User) {
	headers := []string{"ID", "ИМЯ", "EMAIL", "ВОЗРАСТ", "СОЗДАН", "ОБНОВЛЁН"}
	rows := make([][]string, 0, len(users))
	for _, u := range users {
		rows = append(rows, []string{
			strconv.FormatInt(u.ID, 10),
			u.Name,
			u.Email,
			strconv.Itoa(u.Age),
			formatTime(u.CreatedAt),
			formatTime(u.UpdatedAt),
		})
	}
	a.printTable(headers, rows)
}

func (a *app) printTable(headers []string, rows [][]string) {
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = utf8.RuneCountInString(h)
	}
	for _, row := range rows {
		for i, cell := range row {
			if i < len(widths) {
				if n := utf8.RuneCountInString(cell); n > widths[i] {
					widths[i] = n
				}
			}
		}
	}

	line := func(cells []string) {
		parts := make([]string, len(cells))
		for i, cell := range cells {
			parts[i] = padRight(cell, widths[i])
		}
		a.printf("| %s |\n", strings.Join(parts, " | "))
	}

	line(headers)
	sep := make([]string, len(widths))
	for i, w := range widths {
		sep[i] = strings.Repeat("-", w)
	}
	a.printf("+-%s-+\n", strings.Join(sep, "-+-"))
	for _, row := range rows {
		line(row)
	}
}

func padRight(s string, width int) string {
	n := utf8.RuneCountInString(s)
	if n >= width {
		return s
	}
	return s + strings.Repeat(" ", width-n)
}

func (a *app) printError(err error) {
	var apiErr *client.APIError
	var transportErr *client.TransportError

	switch {
	case errors.As(err, &apiErr):
		a.printf("\nОшибка API: HTTP %d, код %s\n", apiErr.Status, apiErr.Code)
		a.printf("  %s\n", apiErr.Message)
		if details := apiErr.DetailsString(); details != "" {
			a.printf("  Детали: %s\n", details)
		}
		if apiErr.RequestID != "" {
			a.printf("  X-Request-ID: %s\n", apiErr.RequestID)
		}
		if apiErr.IsUnauthorized() {
			a.printf("  Подсказка: выполните вход (пункт 3) или регистрацию (пункт 2).\n")
		}
		switch apiErr.Code {
		case "insufficient_role":
			a.printf("  Подсказка: операция доступна только роли admin. Войдите как admin@example.com / admin123.\n")
		case "csrf_token_missing", "csrf_token_invalid":
			a.printf("  Подсказка: обновите CSRF-токен (пункт 13) — он должен совпадать с cookie laba10_csrf.\n")
		}

	case errors.As(err, &transportErr):
		a.printf("\nНе удалось связаться с сервером.\n")
		a.printf("  %v\n", transportErr)
		a.printf("  Проверьте, что сервер запущен: go run ./cmd/server -seed\n")

	case errors.Is(err, client.ErrNotAuthenticated):
		a.printf("\nСначала выполните вход (пункт 3) или регистрацию (пункт 2).\n")

	case errors.Is(err, client.ErrSessionExpired):
		a.printf("\nСессия истекла. Выполните вход снова (пункт 3).\n")

	default:
		a.printf("\nОшибка: %v\n", err)
	}
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

func maskToken(token string) string {
	if len(token) <= 12 {
		return token
	}
	return token[:8] + "..." + token[len(token)-4:]
}

func runSimulation(baseURL string, n int, timeout time.Duration) int {
	if n < 1 {
		n = 1
	}

	fmt.Printf("Запуск %d параллельных клиентов против %s\n", n, baseURL)
	start := time.Now()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		success  int
		failures []string
	)

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := simulateOne(ctx, baseURL, i, timeout); err != nil {
				mu.Lock()
				failures = append(failures, fmt.Sprintf("клиент %d: %v", i+1, err))
				mu.Unlock()
				return
			}
			mu.Lock()
			success++
			mu.Unlock()
		}(i)
	}
	wg.Wait()

	elapsed := time.Since(start)
	fmt.Printf("\nРезультат: успешно %d из %d, ошибок %d, время %s\n",
		success, n, len(failures), elapsed.Round(time.Millisecond))
	for _, failure := range failures {
		fmt.Printf("  - %s\n", failure)
	}
	if len(failures) > 0 {
		return 1
	}
	return 0
}

func simulateOne(ctx context.Context, baseURL string, index int, timeout time.Duration) error {
	dir, err := os.MkdirTemp("", "laba10-sim-*")
	if err != nil {
		return fmt.Errorf("temp dir: %w", err)
	}
	defer os.RemoveAll(dir)

	c := client.New(baseURL,
		client.WithSessionFile(filepath.Join(dir, "session.json")),
		client.WithTimeout(timeout),
	)

	stamp := time.Now().UnixNano()
	accountEmail := fmt.Sprintf("sim.%d.%d.%d@example.com", stamp, os.Getpid(), index)
	userEmail := fmt.Sprintf("sim.user.%d.%d.%d@example.com", stamp, os.Getpid(), index)

	if _, err := c.Register(ctx, model.RegisterInput{
		Name:     fmt.Sprintf("Sim Client %d", index+1),
		Email:    accountEmail,
		Password: "secret123",
	}); err != nil {
		return fmt.Errorf("register: %w", err)
	}

	created, err := c.CreateUser(ctx, model.CreateUserInput{
		Name:  fmt.Sprintf("Sim User %d", index+1),
		Email: userEmail,
		Age:   20 + index%30,
	})
	if err != nil {
		return fmt.Errorf("create user: %w", err)
	}

	if _, _, err := c.ListUsers(ctx, client.ListOptions{Page: 1, Limit: 5}); err != nil {
		return fmt.Errorf("list users: %w", err)
	}
	if _, err := c.GetUser(ctx, created.ID); err != nil {
		return fmt.Errorf("get user: %w", err)
	}
	if _, err := c.UpdateUser(ctx, created.ID, model.UpdateUserInput{
		Name:  created.Name + " (updated)",
		Email: created.Email,
		Age:   created.Age + 1,
	}); err != nil {
		return fmt.Errorf("update user: %w", err)
	}
	if err := c.DeleteUser(ctx, created.ID); err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	if err := c.Logout(ctx); err != nil {
		return fmt.Errorf("logout: %w", err)
	}
	return nil
}

func env(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}
