package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
)

// Minimal Sidecar Extension demonstrating HMAC verification from huabutv-canvas kernel gateway.
func main() {
	secret := os.Getenv("EXT_SECRET")
	addr := os.Getenv("EXT_ADDR")
	if addr == "" {
		addr = ":19090"
	}

	http.HandleFunc("/hello", func(w http.ResponseWriter, r *http.Request) {
		extID := r.Header.Get("X-Kernel-Ext-ID")
		userID := r.Header.Get("X-Kernel-User-ID")
		role := r.Header.Get("X-Kernel-User-Role")
		ts := r.Header.Get("X-Kernel-Timestamp")
		sig := r.Header.Get("X-Kernel-Signature")

		if secret != "" {
			mac := hmac.New(sha256.New, []byte(secret))
			_, _ = fmt.Fprintf(mac, "%s|%s|%s|%s", extID, userID, role, ts)
			expected := hex.EncodeToString(mac.Sum(nil))
			if !hmac.Equal([]byte(expected), []byte(sig)) {
				http.Error(w, "invalid kernel signature", http.StatusUnauthorized)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":      true,
			"message": "Hello from Sidecar extension (zero core modification!)",
			"userId":  userID,
			"role":    role,
		})
	})

	log.Printf("ext-hello-demo listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}
