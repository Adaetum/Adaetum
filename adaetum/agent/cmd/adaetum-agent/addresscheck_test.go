package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAddressCheckHandlerRejectsIPAndUnlistedBeforeProbe(t *testing.T) {
	get := func(_ context.Context, resource string, _ ...string) ([]byte, error) {
		if resource == "ingresses" {
			return []byte(`{"items":[{"spec":{"rules":[{"host":"app.example.test"}]}}]}`), nil
		}
		return []byte(`{"items":[]}`), nil
	}
	mux := http.NewServeMux()
	registerAddressCheck(mux, get, nil)
	for i, host := range []string{"192.0.2.1", "other.example.test"} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/address-check?host="+host, nil)
		req.RemoteAddr = "192.0.2." + string(rune('2'+i)) + ":1234"
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s returned %d, want 400", host, rec.Code)
		}
	}
}

func TestAddressCheckHandlerRateLimitsSameCredential(t *testing.T) {
	get := func(_ context.Context, resource string, _ ...string) ([]byte, error) {
		if resource == "ingresses" {
			return []byte(`{"items":[{"spec":{"rules":[{"host":"app.example.test"}]}}]}`), nil
		}
		return []byte(`{"items":[]}`), nil
	}
	mux := http.NewServeMux()
	registerAddressCheck(mux, get, nil)
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/address-check?host=not-listed.example", nil)
		req.Header.Set("Authorization", "Bearer unique-test-token")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		want := http.StatusBadRequest
		if i == 1 {
			want = http.StatusTooManyRequests
		}
		if rec.Code != want {
			t.Fatalf("request %d returned %d, want %d", i+1, rec.Code, want)
		}
	}
}
