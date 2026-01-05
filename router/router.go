package router

import (
	"goboot/internal/handler"
	"goboot/internal/middleware"

	"github.com/gin-gonic/gin"
)

func SetupRouter(r *gin.Engine) {
	r.Use(middleware.Logger())
	r.Use(middleware.Recovery())
	r.Use(middleware.Cors())
	r.Use(middleware.RateLimiter())

	// 静态文件服务(上传文件访问)
	r.Static("/uploads", "./uploads")

	// 健康检查接口
	r.GET("/ping", handler.Ping)
	r.GET("/health", handler.HealthCheck)

	userHandler := handler.NewUserHandler()
	auditHandler := handler.NewAuditHandler()
	emailHandler := handler.NewEmailHandler()
	uploadHandler := handler.NewUploadHandler()
	configHandler := handler.NewConfigHandler()

	api := r.Group("/api")

	// Public routes
	userAuth := api.Group("/auth")
	userAuth.POST("/register", userHandler.Register)
	userAuth.POST("/login", userHandler.Login)
	userAuth.POST("/refreshToken", userHandler.RefreshToken)
	userAuth.POST("/logout", userHandler.Logout)
	userAuth.POST("/forgotPassword", emailHandler.ForgotPassword)
	userAuth.POST("/resetPassword", emailHandler.ResetPassword)

	// 公开配置(无需登录)
	api.GET("/config/public", configHandler.GetPublicConfigs)

	// User authenticated routes
	auth := api.Group("", middleware.JWTAuth())
	auth.GET("/user/profile", userHandler.GetProfile)
	auth.POST("/user/updateProfile", userHandler.UpdateProfile)
	auth.POST("/user/changePassword", userHandler.ChangePassword)

	// Upload routes (需要登录)
	upload := auth.Group("/upload")
	upload.POST("/file", uploadHandler.UploadFile)
	upload.POST("/image", uploadHandler.UploadImage)
	upload.POST("/files", uploadHandler.UploadFiles)
	upload.POST("/delete", uploadHandler.DeleteFile)
	upload.GET("/info", uploadHandler.GetFileInfo)

	// Admin routes
	admin := api.Group("/admin", middleware.JWTAuth(), middleware.AdminAuth())
	// User management
	admin.POST("/user/list", userHandler.AdminGetUserList)
	admin.POST("/user/add", userHandler.AdminCreateUser)
	admin.GET("/user/detail", userHandler.AdminGetUserDetail)
	admin.POST("/user/update", userHandler.AdminUpdateUser)
	admin.POST("/user/delete", userHandler.AdminDeleteUser)
	admin.POST("/user/resetPassword", userHandler.AdminResetPassword)
	admin.POST("/user/updateStatus", userHandler.AdminUpdateUserStatus)

	// Audit log
	admin.POST("/audit/list", auditHandler.GetAuditLogs)

	// Config management (系统配置管理)
	configAdmin := admin.Group("/config")
	configAdmin.GET("/list", configHandler.GetAllConfigs)
	configAdmin.GET("/group", configHandler.GetConfigsByGroup)
	configAdmin.POST("/add", configHandler.CreateConfig)
	configAdmin.POST("/update", configHandler.UpdateConfig)
	configAdmin.POST("/delete", configHandler.DeleteConfig)
	configAdmin.POST("/batchUpdate", configHandler.BatchUpdateConfigs)
	configAdmin.POST("/refresh", configHandler.RefreshCache)
	configAdmin.GET("/email", configHandler.GetEmailConfig)
	configAdmin.POST("/email", configHandler.UpdateEmailConfig)
}
