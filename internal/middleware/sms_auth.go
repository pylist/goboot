package middleware

import (
	"goboot/internal/service"
	"goboot/pkg/response"

	"github.com/gin-gonic/gin"
)

// SmsAPIAuth 短信 API 签名认证中间件
// 请求头:
//   - X-App-Id: 应用ID
//   - X-Timestamp: Unix 时间戳（秒）
//   - X-Nonce: 随机字符串
//   - X-Signature: HMAC-SHA256 签名
func SmsAPIAuth() gin.HandlerFunc {
	smsService := service.NewSmsService()

	return func(c *gin.Context) {
		appID := c.GetHeader("X-App-Id")
		timestamp := c.GetHeader("X-Timestamp")
		nonce := c.GetHeader("X-Nonce")
		signature := c.GetHeader("X-Signature")

		// 检查必要参数
		if appID == "" || timestamp == "" || nonce == "" || signature == "" {
			response.Unauthorized(c, "缺少认证参数")
			c.Abort()
			return
		}

		// 验证签名
		app, err := smsService.ValidateSignature(appID, timestamp, nonce, signature)
		if err != nil {
			response.Unauthorized(c, err.Error())
			c.Abort()
			return
		}

		// 验证 IP 白名单
		clientIP := c.ClientIP()
		if !smsService.ValidateIPWhiteList(app, clientIP) {
			response.Forbidden(c, "IP 不在白名单中")
			c.Abort()
			return
		}

		// 检查限流
		if err := smsService.CheckRateLimit(app); err != nil {
			response.TooManyRequests(c, err.Error())
			c.Abort()
			return
		}

		// 设置应用信息到上下文
		c.Set("smsApp", app)
		c.Set("smsAppID", app.AppID)

		c.Next()
	}
}
