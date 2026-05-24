package middleware

import (
	"encoding/json"
	"log"
	"net/http"
	"runtime/debug"

	chimw "github.com/go-chi/chi/v5/middleware"
)

type errorResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error"`
}

func Recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wrapped := chimw.NewWrapResponseWriter(w, r.ProtoMajor)
		defer func() {
			if rec := recover(); rec != nil {
				if rec == http.ErrAbortHandler {
					panic(rec)
				}
				log.Printf("panic recovered: %v\n%s", rec, debug.Stack())
				if wrapped.Status() == 0 && wrapped.BytesWritten() == 0 {
					writeJSONError(wrapped, http.StatusInternalServerError, "Internal Server Error")
				}
			}
		}()
		next.ServeHTTP(wrapped, r)
	})
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// Writing to the response can fail in practice — for example when the client
	// disconnects mid-request (broken pipe). We can't do much about it at that point,
	// but we should at least log it so it shows up in the server output rather than
	// silently disappearing.
	if err := json.NewEncoder(w).Encode(errorResponse{Success: false, Error: message}); err != nil {
		log.Printf("failed to write JSON error response: %v", err)
	}
}
