package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestRequireSiteOwner(t *testing.T) {
	owner, other := uuid.New(), uuid.New()
	tests := []struct {
		name       string
		configured uuid.UUID
		signedIn   uuid.UUID
		status     int
	}{
		{"owner", owner, owner, http.StatusNoContent},
		{"other account", owner, other, http.StatusNotFound},
		{"no trusted identity", owner, uuid.Nil, http.StatusNotFound},
		{"unconfigured", uuid.Nil, owner, http.StatusNotFound},
		{"unconfigured without identity", uuid.Nil, uuid.Nil, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := gin.New()
			router.GET("/api/admin/access", func(c *gin.Context) {
				c.Set(userIDKey, tt.signedIn)
			}, RequireSiteOwner(tt.configured), func(c *gin.Context) {
				c.Status(http.StatusNoContent)
			})
			request := httptest.NewRequest(http.MethodGet, "/api/admin/access?userId="+owner.String(), nil)
			request.Header.Set("X-User-Id", owner.String())
			request.Header.Set("X-Role", "admin")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != tt.status || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("got %d %q, want %d no-store", response.Code, response.Header().Get("Cache-Control"), tt.status)
			}
		})
	}
}
