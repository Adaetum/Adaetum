package accounts

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSignInWorksOverAPlainPrivateLinkAndStaysSecureElsewhere(t *testing.T) {
	// Configured for https, as it is on every real machine.
	service := startAuthAt(t, "primary", "https://agent.test")
	proxy := service.Client.PublicProxy()
	guard := &Guard{Client: service.Client}
	page := guard.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))

	send := func(handler http.Handler, method, path, body, cookie string, plain bool) *http.Response {
		request := httptest.NewRequest(method, "http://agent.test"+path, strings.NewReader(body))
		scheme := "https"
		if plain {
			scheme = "http"
		} else {
			request.Header.Set("X-Forwarded-Proto", "https")
		}
		// What Tailscale's proxy adds.
		request.Header.Set("X-Forwarded-Host", "agent.test")
		if body != "" {
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Origin", scheme+"://agent.test")
		}
		if cookie != "" {
			request.Header.Set("Cookie", cookie)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder.Result()
	}
	session := func(response *http.Response) *http.Cookie {
		for _, cookie := range response.Cookies() {
			if strings.HasSuffix(cookie.Name, "better-auth.session_token") {
				return cookie
			}
		}
		return nil
	}

	setup := `{"code":"` + service.setupCode(t) + `","name":"Sam","email":"sam@example.com","password":"` + password + `"}`
	if response := send(proxy, "POST", "/api/setup", setup, "", true); response.StatusCode >= 300 {
		t.Fatalf("setup over http: %d", response.StatusCode)
	}
	login := `{"email":"sam@example.com","password":"` + password + `"}`

	plain := session(send(proxy, "POST", "/api/auth/sign-in/email", login, "", true))
	if plain == nil || plain.Secure || plain.Name != "better-auth.session_token" || !plain.HttpOnly {
		t.Fatalf("a browser on http would drop this cookie: %+v", plain)
	}
	cookie := plain.Name + "=" + plain.Value
	if code := send(page, "GET", "/", "", cookie, true).StatusCode; code != http.StatusOK {
		t.Fatalf("signed in over http but the page answered %d", code)
	}

	secure := session(send(proxy, "POST", "/api/auth/sign-in/email", login, "", false))
	if secure == nil || !secure.Secure || !strings.HasPrefix(secure.Name, "__Secure-") {
		t.Fatalf("the https cookie lost its protection: %+v", secure)
	}
	if code := send(page, "GET", "/", "", cookie, false).StatusCode; code == http.StatusOK {
		t.Fatal("the plain cookie was accepted from an https page")
	}
}
