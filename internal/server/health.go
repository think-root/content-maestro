package server

import (
	"content-maestro/internal/logger"
	"content-maestro/internal/store"
	"net/http"
)

var log = logger.NewLogger()

// HealthHandler answers 200 while the app can read its database
func HealthHandler(s store.StoreInterface) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, err := s.GetAllCronSettings(); err != nil {
			log.Errorf("Health check failed: %v", err)
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}
}
