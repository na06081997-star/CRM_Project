package api

import (
	"net/http/httptest"
	"testing"
)

func TestQueryLimitIsCapped(t *testing.T) {
	for raw, want := range map[string]int{"": 30, "10": 10, "0": 30, "-5": 30, "abc": 30, "1000000": maxPageSize} {
		r := httptest.NewRequest("GET", "/x?limit="+raw, nil)
		if got := qLimit(r, 30); got != want {
			t.Errorf("limit=%q → %d, want %d", raw, got, want)
		}
	}
}
