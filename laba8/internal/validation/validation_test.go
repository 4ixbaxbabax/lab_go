package validation_test

import (
	"strings"
	"testing"

	"laba8/internal/model"
	"laba8/internal/validation"
)

func TestValidateCreateValid(t *testing.T) {
	tests := []struct {
		name string
		in   model.CreateUserInput
	}{
		{"typical", model.CreateUserInput{Name: "Alice Johnson", Email: "alice@example.com", Age: 28}},
		{"minimum age", model.CreateUserInput{Name: "Al", Email: "a@b.co", Age: 1}},
		{"maximum age", model.CreateUserInput{Name: "Old Timer", Email: "old@example.org", Age: 150}},
		{"cyrillic name", model.CreateUserInput{Name: "Иван Петров", Email: "ivan@example.ru", Age: 30}},
		{"plus in email", model.CreateUserInput{Name: "Alice", Email: "alice+lab@example.com", Age: 20}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if errs := validation.ValidateCreate(tc.in); errs != nil {
				t.Fatalf("unexpected errors: %v", errs)
			}
		})
	}
}

func TestValidateCreateInvalid(t *testing.T) {
	tests := []struct {
		name      string
		in        model.CreateUserInput
		wantField string
	}{
		{"empty name", model.CreateUserInput{Name: "", Email: "a@example.com", Age: 20}, "name"},
		{"one char name", model.CreateUserInput{Name: "A", Email: "a@example.com", Age: 20}, "name"},
		{"name too long", model.CreateUserInput{Name: strings.Repeat("a", 101), Email: "a@example.com", Age: 20}, "name"},
		{"empty email", model.CreateUserInput{Name: "Alice", Email: "", Age: 20}, "email"},
		{"email without at", model.CreateUserInput{Name: "Alice", Email: "example.com", Age: 20}, "email"},
		{"email without domain dot", model.CreateUserInput{Name: "Alice", Email: "a@localhost", Age: 20}, "email"},
		{"email with spaces", model.CreateUserInput{Name: "Alice", Email: "a b@example.com", Age: 20}, "email"},
		{"age zero", model.CreateUserInput{Name: "Alice", Email: "a@example.com", Age: 0}, "age"},
		{"age negative", model.CreateUserInput{Name: "Alice", Email: "a@example.com", Age: -5}, "age"},
		{"age too big", model.CreateUserInput{Name: "Alice", Email: "a@example.com", Age: 151}, "age"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			errs := validation.ValidateCreate(tc.in)
			if errs == nil {
				t.Fatal("expected validation errors")
			}
			if _, ok := errs[tc.wantField]; !ok {
				t.Fatalf("errors = %v, want field %q", errs, tc.wantField)
			}
		})
	}
}

func TestValidateCreateMultipleErrors(t *testing.T) {
	errs := validation.ValidateCreate(model.CreateUserInput{Name: "", Email: "bad", Age: 200})
	if len(errs) != 3 {
		t.Fatalf("got %d errors, want 3: %v", len(errs), errs)
	}
}

func TestNormalize(t *testing.T) {
	in := model.CreateUserInput{Name: "  Alice  ", Email: "  Alice@Example.COM  ", Age: 28}
	validation.NormalizeCreate(&in)

	if in.Name != "Alice" {
		t.Errorf("name = %q, want Alice", in.Name)
	}
	if in.Email != "alice@example.com" {
		t.Errorf("email = %q, want alice@example.com", in.Email)
	}
}

func TestUpdateValidationUsesSameRules(t *testing.T) {
	in := model.UpdateUserInput{Name: "A", Email: "bad", Age: 0}
	errs := validation.ValidateUpdate(in)
	if len(errs) != 3 {
		t.Fatalf("got %d errors, want 3: %v", len(errs), errs)
	}
}
