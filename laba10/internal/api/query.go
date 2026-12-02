package api

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"laba10/internal/store"
)

const (
	defaultPage  = 1
	defaultLimit = 10
	maxLimit     = 100
)

func parseListParams(r *http.Request) (store.ListParams, error) {
	q := r.URL.Query()
	p := store.ListParams{
		Page:  defaultPage,
		Limit: defaultLimit,
		Sort:  "id",
		Order: "asc",
	}

	if raw := strings.TrimSpace(q.Get("page")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return p, badRequest("invalid_parameter", "page must be a positive integer")
		}
		p.Page = n
	}

	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > maxLimit {
			return p, badRequest("invalid_parameter", "limit must be an integer between 1 and 100")
		}
		p.Limit = n
	}

	p.Name = strings.TrimSpace(q.Get("name"))
	p.Email = strings.ToLower(strings.TrimSpace(q.Get("email")))

	var err error
	if p.Age, err = parseAge(q, "age"); err != nil {
		return p, err
	}
	if p.MinAge, err = parseAge(q, "min_age"); err != nil {
		return p, err
	}
	if p.MaxAge, err = parseAge(q, "max_age"); err != nil {
		return p, err
	}
	if p.MinAge != nil && p.MaxAge != nil && *p.MinAge > *p.MaxAge {
		return p, badRequest("invalid_parameter", "min_age must be less than or equal to max_age")
	}

	if raw := strings.ToLower(strings.TrimSpace(q.Get("sort"))); raw != "" {
		if !slices.Contains(store.SortableFields, raw) {
			return p, badRequest("invalid_parameter",
				"sort must be one of: "+strings.Join(store.SortableFields, ", "))
		}
		p.Sort = raw
	}

	if raw := strings.ToLower(strings.TrimSpace(q.Get("order"))); raw != "" {
		if raw != "asc" && raw != "desc" {
			return p, badRequest("invalid_parameter", "order must be 'asc' or 'desc'")
		}
		p.Order = raw
	}

	return p, nil
}

func parseAge(q url.Values, key string) (*int, error) {
	raw := strings.TrimSpace(q.Get(key))
	if raw == "" {
		return nil, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 || n > 150 {
		return nil, badRequest("invalid_parameter", key+" must be an integer between 0 and 150")
	}
	return &n, nil
}

func listAllParams() store.ListParams {
	return store.ListParams{Page: 1, Limit: 1, Sort: "id", Order: "asc"}
}
