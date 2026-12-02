package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"laba8/internal/model"
	"laba8/internal/store"
)

func openTestStore(t *testing.T) *store.SQLiteStore {
	t.Helper()
	st, err := store.OpenSQLite(filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestCreateAndGet(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)

	u := &model.User{Name: "Alice", Email: "alice@example.com", Age: 28}
	if err := st.Create(ctx, u); err != nil {
		t.Fatalf("create: %v", err)
	}
	if u.ID == 0 {
		t.Fatal("id was not assigned")
	}

	got, err := st.GetByID(ctx, u.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Name != u.Name || got.Email != u.Email || got.Age != u.Age {
		t.Errorf("got %+v, want %+v", got, u)
	}
}

func TestDuplicateEmail(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)

	if err := st.Create(ctx, &model.User{Name: "Alice", Email: "alice@example.com", Age: 28}); err != nil {
		t.Fatalf("first create: %v", err)
	}
	err := st.Create(ctx, &model.User{Name: "Bob", Email: "alice@example.com", Age: 30})
	if !errors.Is(err, store.ErrEmailTaken) {
		t.Fatalf("err = %v, want ErrEmailTaken", err)
	}
}

func TestGetMissing(t *testing.T) {
	_, err := openTestStore(t).GetByID(context.Background(), 12345)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestUpdateAndDelete(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)

	u := &model.User{Name: "Alice", Email: "alice@example.com", Age: 28}
	if err := st.Create(ctx, u); err != nil {
		t.Fatalf("create: %v", err)
	}

	u.Name = "Alice Cooper"
	u.Email = "alice.cooper@example.com"
	u.Age = 29
	if err := st.Update(ctx, u); err != nil {
		t.Fatalf("update: %v", err)
	}

	got, err := st.GetByID(ctx, u.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Name != "Alice Cooper" || got.Email != "alice.cooper@example.com" || got.Age != 29 {
		t.Errorf("got %+v", got)
	}

	if err := st.Delete(ctx, u.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := st.GetByID(ctx, u.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("after delete err = %v, want ErrNotFound", err)
	}
	if err := st.Delete(ctx, u.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("second delete err = %v, want ErrNotFound", err)
	}
	if err := st.Update(ctx, &model.User{ID: 999, Name: "Ghost", Email: "g@example.com", Age: 30}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("update missing err = %v, want ErrNotFound", err)
	}
}

func TestListFilteringAndPagination(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)

	users := []model.User{
		{Name: "Alice Johnson", Email: "alice@example.com", Age: 28},
		{Name: "Bob Smith", Email: "bob@example.com", Age: 35},
		{Name: "Alice Cooper", Email: "alice.cooper@example.com", Age: 40},
		{Name: "100% Real", Email: "percent@example.com", Age: 22},
	}
	for i := range users {
		if err := st.Create(ctx, &users[i]); err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
	}

	t.Run("name substring", func(t *testing.T) {
		got, total, err := st.List(ctx, store.ListParams{Page: 1, Limit: 10, Name: "Alice", Sort: "id", Order: "asc"})
		if err != nil {
			t.Fatal(err)
		}
		if total != 2 || len(got) != 2 {
			t.Fatalf("total=%d len=%d, want 2/2", total, len(got))
		}
	})

	t.Run("literal percent is not a wildcard", func(t *testing.T) {
		got, total, err := st.List(ctx, store.ListParams{Page: 1, Limit: 10, Name: "100%", Sort: "id", Order: "asc"})
		if err != nil {
			t.Fatal(err)
		}
		if total != 1 || len(got) != 1 || got[0].Name != "100% Real" {
			t.Fatalf("total=%d users=%+v", total, got)
		}
	})

	t.Run("age range", func(t *testing.T) {
		min, max := 30, 40
		got, total, err := st.List(ctx, store.ListParams{
			Page: 1, Limit: 10, MinAge: &min, MaxAge: &max, Sort: "age", Order: "asc",
		})
		if err != nil {
			t.Fatal(err)
		}
		if total != 2 || len(got) != 2 {
			t.Fatalf("total=%d len=%d", total, len(got))
		}
		if got[0].Age != 35 || got[1].Age != 40 {
			t.Errorf("ages = %d, %d", got[0].Age, got[1].Age)
		}
	})

	t.Run("pagination", func(t *testing.T) {
		got, total, err := st.List(ctx, store.ListParams{Page: 2, Limit: 3, Sort: "id", Order: "asc"})
		if err != nil {
			t.Fatal(err)
		}
		if total != 4 || len(got) != 1 {
			t.Fatalf("total=%d len=%d, want 4/1", total, len(got))
		}
		if got[0].ID != users[3].ID {
			t.Errorf("id = %d, want %d", got[0].ID, users[3].ID)
		}
	})

	t.Run("unknown sort falls back to id", func(t *testing.T) {
		got, _, err := st.List(ctx, store.ListParams{Page: 1, Limit: 10, Sort: "drop table users", Order: "asc"})
		if err != nil {
			t.Fatal(err)
		}
		for i := 1; i < len(got); i++ {
			if got[i-1].ID > got[i].ID {
				t.Fatalf("not sorted by id")
			}
		}
	})
}

func TestMigrationsAreIdempotentAndDataSurvivesReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "reopen.db")

	st1, err := store.OpenSQLite(path)
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	if err := st1.Create(ctx, &model.User{Name: "Alice", Email: "alice@example.com", Age: 28}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := st1.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	st2, err := store.OpenSQLite(path)
	if err != nil {
		t.Fatalf("second open: %v", err)
	}
	defer st2.Close()

	_, total, err := st2.List(ctx, store.ListParams{Page: 1, Limit: 10, Sort: "id", Order: "asc"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if total != 1 {
		t.Fatalf("total = %d, want 1", total)
	}
}
