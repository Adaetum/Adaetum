package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/Adaetum/Adaetum/agent/internal/addresscheck"
)

type addressGet func(context.Context, string, ...string) ([]byte, error)

var addressCheckLimiter = addresscheck.NewLimiter(2 * time.Second)

func registerAddressCheck(mux *http.ServeMux, get addressGet, guard func(http.Handler) http.Handler) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		credential := r.Header.Get("Authorization") + "\x00" + r.Header.Get("Cookie")
		key := personName(r)
		if credential != "\x00" {
			sum := sha256.Sum256([]byte(credential))
			key = fmt.Sprintf("session:%x", sum[:])
		}
		if key == "" {
			key = "peer:" + peerIP(r.RemoteAddr)
		}
		if !addressCheckLimiter.Allow(key) {
			http.Error(w, "Please wait a moment before checking another address.", http.StatusTooManyRequests)
			return
		}
		host := r.URL.Query().Get("host")
		var allowed []string
		data, err := get(r.Context(), "ingresses", "-A")
		if err == nil {
			var list struct {
				Items []struct {
					Spec struct {
						Rules []struct {
							Host string `json:"host"`
						} `json:"rules"`
						TLS []struct {
							Hosts []string `json:"hosts"`
						} `json:"tls"`
					} `json:"spec"`
				} `json:"items"`
			}
			if json.Unmarshal(data, &list) == nil {
				for _, item := range list.Items {
					for _, rule := range item.Spec.Rules {
						if rule.Host != "" {
							allowed = append(allowed, rule.Host)
						}
					}
					for _, tls := range item.Spec.TLS {
						allowed = append(allowed, tls.Hosts...)
					}
				}
			}
		}
		certData, certErr := get(r.Context(), "certificates.cert-manager.io", "-A")
		if certErr == nil {
			var list struct {
				Items []struct {
					Spec struct {
						DNSNames []string `json:"dnsNames"`
					} `json:"spec"`
				} `json:"items"`
			}
			if json.Unmarshal(certData, &list) == nil {
				for _, item := range list.Items {
					allowed = append(allowed, item.Spec.DNSNames...)
				}
			}
		}
		if r.Method != http.MethodGet || len(allowed) == 0 {
			http.Error(w, "address check unavailable", http.StatusServiceUnavailable)
			return
		}
		result, err := addresscheck.Check(r.Context(), host, allowed, time.Now())
		if err != nil {
			if err == addresscheck.ErrBusy {
				http.Error(w, "Address checks are busy. Please try again shortly.", http.StatusTooManyRequests)
				return
			}
			http.Error(w, "host is not listed in cluster address settings", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	})
	if guard != nil {
		mux.Handle("/api/v1/address-check", guard(h))
	} else {
		mux.Handle("/api/v1/address-check", h)
	}
}

func peerIP(remote string) string {
	host, _, err := net.SplitHostPort(remote)
	if err == nil {
		return host
	}
	return remote
}
