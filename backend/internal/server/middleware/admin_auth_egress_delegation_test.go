//go:build unit

package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/egresspanel"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAdminAuthEgressPanelDelegation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	egresspanel.SetDelegationSecret("test-secret")
	t.Cleanup(func() { egresspanel.SetDelegationSecret("") })

	users := map[int64]*service.User{
		1: {ID: 1, Email: "admin@example.com", Role: service.RoleAdmin, Status: service.StatusActive},
		2: {ID: 2, Email: "user@example.com", Role: service.RoleUser, Status: service.StatusActive},
		3: {ID: 3, Email: "off@example.com", Role: service.RoleAdmin, Status: service.StatusDisabled},
	}
	userService := service.NewUserService(&stubUserRepo{
		getByID: func(ctx context.Context, id int64) (*service.User, error) {
			u, ok := users[id]
			if !ok {
				return nil, service.ErrUserNotFound
			}
			clone := *u
			return &clone, nil
		},
	}, nil, nil, nil)

	router := gin.New()
	router.Use(gin.HandlerFunc(NewAdminAuthMiddleware(nil, userService, nil, nil)))
	handler := func(c *gin.Context) {
		subject, _ := GetAuthSubjectFromContext(c)
		c.JSON(http.StatusOK, gin.H{"uid": subject.UserID, "method": c.GetString("auth_method")})
	}
	router.GET("/api/v1/admin/accounts", handler)
	router.PUT("/api/v1/admin/accounts/:id", handler)
	router.GET("/api/v1/admin/settings", handler)

	do := func(method, path, token string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set(egresspanel.DelegationHeader, token)
		router.ServeHTTP(w, req)
		return w
	}
	mint := func(uid int64, at time.Time) string {
		token, err := egresspanel.MintDelegation(uid, at)
		require.NoError(t, err)
		return token
	}

	t.Run("allowed_route_as_issuing_admin", func(t *testing.T) {
		w := do(http.MethodPut, "/api/v1/admin/accounts/9", mint(1, time.Now()))
		require.Equal(t, http.StatusOK, w.Code)
		require.Contains(t, w.Body.String(), `"uid":1`)
		require.Contains(t, w.Body.String(), egresspanel.AuthMethodDelegation)
	})

	t.Run("route_outside_allowlist_forbidden", func(t *testing.T) {
		w := do(http.MethodGet, "/api/v1/admin/settings", mint(1, time.Now()))
		require.Equal(t, http.StatusForbidden, w.Code)
	})

	t.Run("expired_rejected", func(t *testing.T) {
		w := do(http.MethodGet, "/api/v1/admin/accounts", mint(1, time.Now().Add(-egresspanel.DelegationTTL-time.Second)))
		require.Equal(t, http.StatusUnauthorized, w.Code)
		require.Contains(t, w.Body.String(), "TOKEN_EXPIRED")
	})

	t.Run("tampered_rejected", func(t *testing.T) {
		token := mint(1, time.Now())
		w := do(http.MethodGet, "/api/v1/admin/accounts", token[:len(token)-2]+"xx")
		require.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("non_admin_or_disabled_rejected", func(t *testing.T) {
		require.Equal(t, http.StatusUnauthorized, do(http.MethodGet, "/api/v1/admin/accounts", mint(2, time.Now())).Code)
		require.Equal(t, http.StatusUnauthorized, do(http.MethodGet, "/api/v1/admin/accounts", mint(3, time.Now())).Code)
	})

	t.Run("rejected_when_panel_disabled", func(t *testing.T) {
		token := mint(1, time.Now())
		egresspanel.SetDelegationSecret("")
		defer egresspanel.SetDelegationSecret("test-secret")
		require.Equal(t, http.StatusUnauthorized, do(http.MethodGet, "/api/v1/admin/accounts", token).Code)
	})
}
