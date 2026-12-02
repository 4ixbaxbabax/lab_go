package validation_test

import (
	"testing"

	"laba10/internal/model"
	"laba10/internal/validation"
)

func TestValidateCreate(t *testing.T) {
	valid := model.CreateUserInput{Name: "Alice", Email: "alice@example.com", Age: 28}
	if errs := validation.ValidateCreate(valid); errs != nil {
		t.Fatalf("valid input rejected: %v", errs)
	}

	cases := []struct {
		name  string
		input model.CreateUserInput
		field string
	}{
		{"short name", model.CreateUserInput{Name: "A", Email: "a@example.com", Age: 20}, "name"},
		{"long name", model.CreateUserInput{Name: string(make([]rune, 101)), Email: "a@example.com", Age: 20}, "name"},
		{"bad email", model.CreateUserInput{Name: "Alice", Email: "nope", Age: 20}, "email"},
		{"age low", model.CreateUserInput{Name: "Alice", Email: "a@example.com", Age: 0}, "age"},
		{"age high", model.CreateUserInput{Name: "Alice", Email: "a@example.com", Age: 151}, "age"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := validation.ValidateCreate(tc.input)
			if errs == nil {
				t.Fatal("invalid input accepted")
			}
			if _, ok := errs[tc.field]; !ok {
				t.Fatalf("expected an error for %q, got %v", tc.field, errs)
			}
		})
	}
}

func TestNormalize(t *testing.T) {
	in := model.CreateUserInput{Name: "  Alice  ", Email: "  ALICE@Example.COM "}
	validation.NormalizeCreate(&in)
	if in.Name != "Alice" || in.Email != "alice@example.com" {
		t.Fatalf("NormalizeCreate = %+v", in)
	}

	register := model.RegisterInput{Name: " Bob ", Email: " BOB@Example.com ", Password: " pass word "}
	validation.NormalizeRegister(&register)
	if register.Name != "Bob" || register.Email != "bob@example.com" {
		t.Fatalf("NormalizeRegister = %+v", register)
	}
	if register.Password != " pass word " {
		t.Fatal("NormalizeRegister must not trim the password")
	}
}

func TestValidateRegister(t *testing.T) {
	valid := model.RegisterInput{Name: "Alice", Email: "alice@example.com", Password: "secret123"}
	if errs := validation.ValidateRegister(valid); errs != nil {
		t.Fatalf("valid register rejected: %v", errs)
	}

	short := valid
	short.Password = "short"
	if errs := validation.ValidateRegister(short); errs["password"] == "" {
		t.Fatalf("short password accepted: %v", errs)
	}

	empty := valid
	empty.Password = ""
	if errs := validation.ValidateRegister(empty); errs["password"] == "" {
		t.Fatalf("empty password accepted: %v", errs)
	}
}

func TestValidateLogin(t *testing.T) {
	if errs := validation.ValidateLogin(model.LoginInput{
		Email: "alice@example.com", Password: "secret123",
	}); errs != nil {
		t.Fatalf("valid login rejected: %v", errs)
	}

	if errs := validation.ValidateLogin(model.LoginInput{}); len(errs) != 2 {
		t.Fatalf("empty login errors = %v, want email and password", errs)
	}
}
