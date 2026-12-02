package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"laba10/internal/model"
	"laba10/internal/store"
)

func newStore(t *testing.T) *store.SQLiteStore {
	t.Helper()
	st, err := store.OpenSQLite(":memory:")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestUserStore(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()

	u := &model.User{Name: "Alice", Email: "alice@example.com", Age: 28}
	if err := st.Create(ctx, u); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if u.ID == 0 || u.CreatedAt.IsZero() || u.UpdatedAt.IsZero() {
		t.Fatalf("Create did not fill fields: %+v", u)
	}

	got, err := st.GetByID(ctx, u.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Email != "alice@example.com" || got.Age != 28 {
		t.Fatalf("GetByID = %+v", got)
	}

	duplicate := &model.User{Name: "Alice 2", Email: "alice@example.com", Age: 30}
	if err := st.Create(ctx, duplicate); !errors.Is(err, store.ErrEmailTaken) {
		t.Fatalf("duplicate Create = %v, want ErrEmailTaken", err)
	}

	minAge, maxAge := 20, 30
	users, total, err := st.List(ctx, store.ListParams{
		Page: 1, Limit: 10, Name: "ali", MinAge: &minAge, MaxAge: &maxAge, Sort: "age", Order: "desc",
	})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total != 1 || len(users) != 1 || users[0].ID != u.ID {
		t.Fatalf("List = %d users, total %d", len(users), total)
	}

	u.Name = "Alice Cooper"
	u.Age = 29
	if err := st.Update(ctx, u); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if u.Name != "Alice Cooper" || u.Age != 29 {
		t.Fatalf("Update did not refresh fields: %+v", u)
	}

	if err := st.Delete(ctx, u.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := st.GetByID(ctx, u.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetByID after delete = %v, want ErrNotFound", err)
	}
	if err := st.Delete(ctx, u.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("second Delete = %v, want ErrNotFound", err)
	}
}

func TestAccountStore(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()

	account := &model.Account{
		Name:         "Admin",
		Email:        "Admin@Example.com",
		PasswordHash: "hash",
		Role:         "admin",
	}
	if err := st.CreateAccount(ctx, account); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	if account.ID == 0 {
		t.Fatal("CreateAccount did not set ID")
	}

	byEmail, err := st.GetAccountByEmail(ctx, "admin@example.com")
	if err != nil {
		t.Fatalf("GetAccountByEmail: %v", err)
	}
	if byEmail.ID != account.ID || byEmail.Role != "admin" {
		t.Fatalf("GetAccountByEmail = %+v", byEmail)
	}

	byID, err := st.GetAccountByID(ctx, account.ID)
	if err != nil {
		t.Fatalf("GetAccountByID: %v", err)
	}
	if byID.Email != "admin@example.com" {
		t.Fatalf("GetAccountByID = %+v", byID)
	}

	duplicate := &model.Account{Name: "Admin 2", Email: "admin@example.com", PasswordHash: "hash"}
	if err := st.CreateAccount(ctx, duplicate); !errors.Is(err, store.ErrAccountEmailTaken) {
		t.Fatalf("duplicate CreateAccount = %v, want ErrAccountEmailTaken", err)
	}

	if _, err := st.GetAccountByEmail(ctx, "missing@example.com"); !errors.Is(err, store.ErrAccountNotFound) {
		t.Fatalf("missing account = %v, want ErrAccountNotFound", err)
	}
}

func TestSessionStore(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()

	account := &model.Account{Name: "User", Email: "user@example.com", PasswordHash: "hash"}
	if err := st.CreateAccount(ctx, account); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	session := &model.Session{
		TokenHash:  "hash-1",
		AccountID:  account.ID,
		CreatedAt:  now,
		ExpiresAt:  now.Add(time.Hour),
		LastUsedAt: now,
	}
	if err := st.CreateSession(ctx, session); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	got, err := st.GetSession(ctx, "hash-1")
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}
	if got.AccountID != account.ID {
		t.Fatalf("GetSession = %+v", got)
	}

	expired := &model.Session{
		TokenHash:  "hash-expired",
		AccountID:  account.ID,
		CreatedAt:  now.Add(-2 * time.Hour),
		ExpiresAt:  now.Add(-time.Hour),
		LastUsedAt: now.Add(-2 * time.Hour),
	}
	if err := st.CreateSession(ctx, expired); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetSession(ctx, "hash-expired"); !errors.Is(err, store.ErrSessionExpired) {
		t.Fatalf("expired session = %v, want ErrSessionExpired", err)
	}

	if _, err := st.GetSession(ctx, "unknown"); !errors.Is(err, store.ErrSessionNotFound) {
		t.Fatalf("unknown session = %v, want ErrSessionNotFound", err)
	}

	if err := st.DeleteSession(ctx, "hash-1"); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if err := st.DeleteSession(ctx, "hash-1"); err != nil {
		t.Fatalf("second DeleteSession: %v", err)
	}

	removed, err := st.DeleteExpiredSessions(ctx, now)
	if err != nil {
		t.Fatalf("DeleteExpiredSessions: %v", err)
	}
	if removed != 1 {
		t.Fatalf("DeleteExpiredSessions removed %d, want 1", removed)
	}
}

func TestSessionManagement(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()

	account := &model.Account{Name: "Multi", Email: "multi@example.com", PasswordHash: "hash"}
	if err := st.CreateAccount(ctx, account); err != nil {
		t.Fatal(err)
	}
	other := &model.Account{Name: "Other", Email: "other@example.com", PasswordHash: "hash"}
	if err := st.CreateAccount(ctx, other); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	for i, hash := range []string{"s1", "s2", "s3"} {
		session := &model.Session{
			TokenHash:  hash,
			AccountID:  account.ID,
			CreatedAt:  now.Add(time.Duration(i) * time.Minute),
			ExpiresAt:  now.Add(time.Hour),
			LastUsedAt: now.Add(time.Duration(i) * time.Minute),
		}
		if err := st.CreateSession(ctx, session); err != nil {
			t.Fatal(err)
		}
	}
	foreign := &model.Session{
		TokenHash:  "foreign",
		AccountID:  other.ID,
		CreatedAt:  now,
		ExpiresAt:  now.Add(time.Hour),
		LastUsedAt: now,
	}
	if err := st.CreateSession(ctx, foreign); err != nil {
		t.Fatal(err)
	}

	sessions, err := st.ListSessions(ctx, account.ID)
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(sessions) != 3 {
		t.Fatalf("ListSessions returned %d sessions, want 3", len(sessions))
	}
	if sessions[0].TokenHash != "s3" || sessions[2].TokenHash != "s1" {
		t.Fatalf("unexpected order: %+v", sessions)
	}
	for _, session := range sessions {
		if session.TokenHash == "foreign" {
			t.Fatal("ListSessions leaked another account's session")
		}
	}

	touchedAt := now.Add(30 * time.Minute).Truncate(time.Millisecond)
	if err := st.TouchSession(ctx, "s1", touchedAt); err != nil {
		t.Fatalf("TouchSession: %v", err)
	}
	refreshed, err := st.GetSession(ctx, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if !refreshed.LastUsedAt.Equal(touchedAt) {
		t.Fatalf("LastUsedAt = %v, want %v", refreshed.LastUsedAt, touchedAt)
	}

	revoked, err := st.DeleteOtherSessions(ctx, account.ID, "s1")
	if err != nil {
		t.Fatalf("DeleteOtherSessions: %v", err)
	}
	if revoked != 2 {
		t.Fatalf("revoked %d sessions, want 2", revoked)
	}
	if _, err := st.GetSession(ctx, "s1"); err != nil {
		t.Fatalf("current session was revoked: %v", err)
	}
	for _, hash := range []string{"s2", "s3"} {
		if _, err := st.GetSession(ctx, hash); !errors.Is(err, store.ErrSessionNotFound) {
			t.Fatalf("%s = %v, want ErrSessionNotFound", hash, err)
		}
	}
	if _, err := st.GetSession(ctx, "foreign"); err != nil {
		t.Fatalf("other account's session was revoked: %v", err)
	}
}
