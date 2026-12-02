package validation

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"laba10/internal/model"
)

const (
	NameMinLen  = 2
	NameMaxLen  = 100
	EmailMaxLen = 254
	AgeMin      = 1
	AgeMax      = 150

	PasswordMinLen = 8
	PasswordMaxLen = 128
)

var emailRe = regexp.MustCompile(`^[A-Za-z0-9._%+\-]+@[A-Za-z0-9](?:[A-Za-z0-9\-]*[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9\-]*[A-Za-z0-9])?)+$`)

type FieldErrors map[string]string

func (f FieldErrors) Error() string {
	keys := make([]string, 0, len(f))
	for k := range f {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s: %s", k, f[k]))
	}
	return "validation failed: " + strings.Join(parts, "; ")
}

func NormalizeCreate(in *model.CreateUserInput) {
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
}

func NormalizeUpdate(in *model.UpdateUserInput) {
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
}

func ValidateCreate(in model.CreateUserInput) FieldErrors {
	return validateUser(in.Name, in.Email, in.Age)
}

func ValidateUpdate(in model.UpdateUserInput) FieldErrors {
	return validateUser(in.Name, in.Email, in.Age)
}

func validateUser(name, email string, age int) FieldErrors {
	errs := FieldErrors{}

	switch {
	case name == "":
		errs["name"] = "name is required"
	case utf8.RuneCountInString(name) < NameMinLen:
		errs["name"] = fmt.Sprintf("name must be at least %d characters", NameMinLen)
	case utf8.RuneCountInString(name) > NameMaxLen:
		errs["name"] = fmt.Sprintf("name must be at most %d characters", NameMaxLen)
	}

	switch {
	case email == "":
		errs["email"] = "email is required"
	case len(email) > EmailMaxLen:
		errs["email"] = fmt.Sprintf("email must be at most %d characters", EmailMaxLen)
	case !emailRe.MatchString(email):
		errs["email"] = "email must be a valid email address"
	}

	if age < AgeMin || age > AgeMax {
		errs["age"] = fmt.Sprintf("age must be between %d and %d", AgeMin, AgeMax)
	}

	if len(errs) == 0 {
		return nil
	}
	return errs
}
