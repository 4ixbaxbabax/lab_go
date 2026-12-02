package api

import (
	"net/http"
	"time"
)

func (s *Server) setAuthCookies(w http.ResponseWriter, accessToken, csrfToken string, expires time.Time) {
	remaining := int(time.Until(expires).Seconds())
	if remaining < 1 {
		remaining = 1
	}

	http.SetCookie(w, &http.Cookie{
		Name:     CookieSessionName,
		Value:    accessToken,
		Path:     "/",
		Expires:  expires,
		MaxAge:   remaining,
		HttpOnly: true,
		Secure:   s.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     CookieCSRFName,
		Value:    csrfToken,
		Path:     "/",
		Expires:  expires,
		MaxAge:   remaining,
		HttpOnly: false,
		Secure:   s.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) setCSRFCookie(w http.ResponseWriter, csrfToken string, expires time.Time) {
	remaining := int(time.Until(expires).Seconds())
	if remaining < 1 {
		remaining = 1
	}
	http.SetCookie(w, &http.Cookie{
		Name:     CookieCSRFName,
		Value:    csrfToken,
		Path:     "/",
		Expires:  expires,
		MaxAge:   remaining,
		HttpOnly: false,
		Secure:   s.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearAuthCookies(w http.ResponseWriter) {
	expired := time.Unix(1, 0).UTC()
	for _, name := range []string{CookieSessionName, CookieCSRFName} {
		http.SetCookie(w, &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     "/",
			Expires:  expired,
			MaxAge:   -1,
			HttpOnly: name == CookieSessionName,
			Secure:   s.secureCookies,
			SameSite: http.SameSiteLaxMode,
		})
	}
}
