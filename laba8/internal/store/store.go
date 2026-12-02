package store

import (
	"context"
	"errors"

	"laba8/internal/model"
)

var (
	ErrNotFound   = errors.New("user not found")
	ErrEmailTaken = errors.New("email already exists")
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
