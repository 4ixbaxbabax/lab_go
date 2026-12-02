package validation

import (
	"fmt"
	"strings"

	"laba10/internal/model"
)

func NormalizeRegister(in *model.RegisterInput) {
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
}

func NormalizeLogin(in *model.LoginInput) {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
}

func ValidateRegister(in model.RegisterInput) FieldErrors {
	errs := validateUser(in.Name, in.Email, 1)
	if errs == nil {
		errs = FieldErrors{}
	}

	switch {
	case in.Password == "":
		errs["password"] = "password is required"
	case len(in.Password) < PasswordMinLen:
		errs["password"] = fmt.Sprintf("password must be at least %d characters", PasswordMinLen)
	case len(in.Password) > PasswordMaxLen:
		errs["password"] = fmt.Sprintf("password must be at most %d characters", PasswordMaxLen)
	}

	if len(errs) == 0 {
		return nil
	}
	return errs
}

func ValidateLogin(in model.LoginInput) FieldErrors {
	errs := FieldErrors{}
	if in.Email == "" {
		errs["email"] = "email is required"
	} else if len(in.Email) > EmailMaxLen || !emailRe.MatchString(in.Email) {
		errs["email"] = "email must be a valid email address"
	}
	if in.Password == "" {
		errs["password"] = "password is required"
	}
	if len(errs) == 0 {
		return nil
	}
	return errs
}
