package transport

import (
	"net/http"
	"strings"
)

// ExtractAPIKey extracts the API key from the request:
// 1. api-key header
// 2. x-api-key header
// 3. Authorization: Bearer <key>
func ExtractAPIKey(r *http.Request) (string, bool) {
	if key := r.Header.Get("api-key"); key != "" {
		return key, true
	}

	if key := r.Header.Get("x-api-key"); key != "" {
		return key, true
	}

	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		key := strings.TrimPrefix(auth, "Bearer ")
		if key != "" {
			return key, true
		}
	}

	return "", false
}
