package accounts

import (
	"net/http"
	"strings"
)

// Sign-in over a plain-HTTP private link.
//
// The auth service is configured for https, so its cookies are marked Secure and carry the
// __Secure- name prefix, and a browser throws both away on an http:// page. That is right
// everywhere except one place: a tailnet without HTTPS certificates, where the Tailscale
// proxy serves the agent's link over HTTP inside the already encrypted tailnet. Only for
// those requests the cookie is renamed and unmarked on the way out, and offered under the
// auth service's own name on the way back. Every HTTPS visitor keeps the Secure cookie.

const (
	securePrefix = "__Secure-"
	cookiePrefix = "better-auth."
)

// plainLink reports whether the browser reached a proxy in front of the agent over HTTP.
// Tailscale sets X-Forwarded-Host on everything it passes on, and X-Forwarded-Proto only
// for HTTPS. A direct visitor sends neither and is on the agent's own TLS. Someone who
// forges the headers only weakens the cookie of their own request.
func plainLink(r *http.Request) bool {
	return r.Header.Get("X-Forwarded-Host") != "" && !strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// sessionCookies returns the request's Cookie header as the auth service expects it.
func sessionCookies(r *http.Request) string {
	header := strings.Join(r.Header.Values("Cookie"), "; ")
	if !plainLink(r) {
		return header
	}
	out := header
	for _, part := range strings.Split(header, ";") {
		// The original stays too: an auth service configured for http uses the plain name.
		if part = strings.TrimSpace(part); strings.HasPrefix(part, cookiePrefix) {
			out += "; " + securePrefix + part
		}
	}
	return out
}

// unmarkCookies makes the auth service's cookies acceptable to a browser on an http page.
func unmarkCookies(header http.Header) {
	cookies := header.Values("Set-Cookie")
	header.Del("Set-Cookie")
	for _, cookie := range cookies {
		parts := strings.Split(strings.TrimPrefix(cookie, securePrefix), ";")
		kept := parts[:1]
		for _, attribute := range parts[1:] {
			if !strings.EqualFold(strings.TrimSpace(attribute), "Secure") {
				kept = append(kept, attribute)
			}
		}
		header.Add("Set-Cookie", strings.Join(kept, ";"))
	}
}
