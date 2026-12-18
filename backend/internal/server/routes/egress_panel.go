package routes

import (
	"log"
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/egresspanel"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// RegisterEgressPanelRoutes 挂载出口管理面板（见 internal/egresspanel）。
//
//	GET  /api/v1/egress-panel/        面板页面（不含数据，只允许同源 iframe 嵌入）
//	ANY  /api/v1/egress-panel/api/*   管理员鉴权 + 审计后转发到面板 /api/*
//	GET  /api/v1/admin/egress-panel/status  供管理后台判断是否已配置
func RegisterEgressPanelRoutes(
	v1 *gin.RouterGroup,
	adminAuth middleware.AdminAuthMiddleware,
	auditLog middleware.AuditLogMiddleware,
	settingService *service.SettingService,
	cfg *config.Config,
) {
	proxy, err := egresspanel.New(cfg.EgressPanel.URL)
	if err != nil {
		log.Printf("Warning: egress panel disabled: %v", err)
		proxy = nil
	}
	// 面板启用时才接受委托令牌；签名密钥由 JWT 密钥派生，不需要额外配置
	if proxy != nil {
		egresspanel.SetDelegationSecret(cfg.JWT.Secret)
		proxy.SubjectID = func(c *gin.Context) (int64, bool) {
			subject, ok := middleware.GetAuthSubjectFromContext(c)
			return subject.UserID, ok && subject.UserID > 0
		}
	} else {
		egresspanel.SetDelegationSecret("")
	}

	v1.GET("/admin/egress-panel/status", gin.HandlerFunc(adminAuth), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"code": 0, "message": "success", "data": gin.H{"enabled": proxy != nil}})
	})

	group := v1.Group(egresspanel.RoutePrefix)
	if proxy == nil {
		notConfigured := func(c *gin.Context) {
			c.JSON(http.StatusNotFound, gin.H{"error": "出口管理面板未配置（EGRESS_PANEL_URL）"})
		}
		group.GET("/", notConfigured)
		group.Any("/api/*path", notConfigured)
		return
	}

	group.GET("/", proxy.ServeIndex)
	api := group.Group("/api")
	api.Use(gin.HandlerFunc(adminAuth))
	api.Use(gin.HandlerFunc(auditLog))
	api.Use(middleware.AdminComplianceGuard(settingService))
	api.Any("/*path", proxy.ServeAPI)
}
