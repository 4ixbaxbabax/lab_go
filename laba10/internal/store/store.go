package store

import (
	"context"
	"errors"
	"time"

	"laba10/internal/model"
)

var (
	ErrNotFound   = errors.New("user not found")
	ErrEmailTaken = errors.New("email already exists")

	ErrAccountNotFound   = errors.New("account not found")
	ErrAccountEmailTaken = errors.New("account email already exists")

	ErrSessionNotFound = errors.New("session not found")
	ErrSessionExpired  = errors.New("session expired")
)

type ListParams struct {
	Page   int
	Limit  int
	Name   string
	Email  string
	Age    *int
	MinAge *int
	MaxAge *int
	Sort   string
	Order  string
}

type UserStore interface {
	Create(ctx context.Context, u *model.User) error
	GetByID(ctx context.Context, id int64) (*model.User, error)
	List(ctx context.Context, p ListParams) (users []model.User, total int, err error)
	Update(ctx context.Context, u *model.User) error
	Delete(ctx context.Context, id int64) error
}

type AccountStore interface {
	CreateAccount(ctx context.Context, a *model.Account) error
	GetAccountByID(ctx context.Context, id int64) (*model.Account, error)
	GetAccountByEmail(ctx context.Context, email string) (*model.Account, error)
	ListAccounts(ctx context.Context) ([]model.Account, error)
}

type SessionStore interface {
	CreateSession(ctx context.Context, s *model.Session) error
	GetSession(ctx context.Context, tokenHash string) (*model.Session, error)
	DeleteSession(ctx context.Context, tokenHash string) error
	DeleteExpiredSessions(ctx context.Context, now time.Time) (int64, error)
	ListSessions(ctx context.Context, accountID int64) ([]model.Session, error)
	DeleteOtherSessions(ctx context.Context, accountID int64, keepTokenHash string) (int64, error)
	TouchSession(ctx context.Context, tokenHash string, at time.Time) error
}

type Store interface {
	UserStore
	AccountStore
	SessionStore
}
