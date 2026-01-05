package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"goboot/config"
	"goboot/internal/model"
	"goboot/pkg/database"
	"goboot/pkg/logger"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
)

// SmsProvider 短信服务商接口
type SmsProvider interface {
	// Send 发送短信
	Send(ctx context.Context, req *SmsSendRequest) (*SmsSendResponse, error)
	// Name 服务商名称
	Name() string
}

// SmsSendRequest 发送请求
type SmsSendRequest struct {
	Mobile     string            `json:"mobile"`
	Content    string            `json:"content,omitempty"`
	TemplateID string            `json:"templateId,omitempty"`
	Params     map[string]string `json:"params,omitempty"`
}

// SmsSendResponse 发送响应
type SmsSendResponse struct {
	SendID   string `json:"sendId"`
	Success  bool   `json:"success"`
	ErrorMsg string `json:"errorMsg,omitempty"`
}

// SmsService 短信服务
type SmsService struct {
	provider SmsProvider
}

var defaultSmsService *SmsService

func NewSmsService() *SmsService {
	if defaultSmsService == nil {
		defaultSmsService = &SmsService{
			provider: initSmsProvider(),
		}
	}
	return defaultSmsService
}

// initSmsProvider 根据配置初始化短信服务商
func initSmsProvider() SmsProvider {
	if config.AppConfig == nil {
		return &MockSmsProvider{}
	}

	switch config.AppConfig.SMS.Provider {
	case "submail":
		cfg := config.AppConfig.SMS.SubMail
		if cfg.AppID == "" || cfg.AppKey == "" {
			logger.Warn("SUBMAIL config incomplete, using mock provider")
			return &MockSmsProvider{}
		}
		logger.Info("Using SUBMAIL SMS provider")
		return InitSubMailProvider(cfg.AppID, cfg.AppKey, cfg.SignType, cfg.Sender)
	default:
		logger.Info("Using Mock SMS provider")
		return &MockSmsProvider{}
	}
}

// SetProvider 设置短信服务商
func (s *SmsService) SetProvider(provider SmsProvider) {
	s.provider = provider
}

// SendSingle 发送单条短信
func (s *SmsService) SendSingle(appID string, req *SmsSendRequest, ip string) (*model.SmsRecord, error) {
	// 创建发送记录
	paramsJSON, _ := json.Marshal(req.Params)
	record := &model.SmsRecord{
		AppID:      appID,
		Mobile:     req.Mobile,
		Content:    req.Content,
		TemplateID: req.TemplateID,
		Params:     string(paramsJSON),
		Provider:   s.provider.Name(),
		Status:     model.SmsStatusSending,
		IP:         ip,
	}
	if err := model.CreateSmsRecord(record); err != nil {
		return nil, err
	}

	// 发送短信
	start := time.Now()
	resp, err := s.provider.Send(context.Background(), req)
	cost := int(time.Since(start).Milliseconds())

	now := time.Now()
	record.Cost = cost
	record.SentAt = &now

	if err != nil {
		record.Status = model.SmsStatusFailed
		record.ErrorMsg = err.Error()
	} else if !resp.Success {
		record.Status = model.SmsStatusFailed
		record.ErrorMsg = resp.ErrorMsg
	} else {
		record.Status = model.SmsStatusSuccess
		record.SendID = resp.SendID
	}

	// 更新记录
	if err := model.UpdateSmsRecord(record); err != nil {
		logger.Error("Failed to update sms record", slog.Any("error", err))
	}

	return record, nil
}

// SendBatch 批量发送短信（相同内容）
func (s *SmsService) SendBatch(appID string, mobiles []string, content, templateID string, params map[string]string, ip string) ([]*model.SmsRecord, error) {
	if len(mobiles) == 0 {
		return nil, errors.New("手机号列表不能为空")
	}
	if len(mobiles) > 1000 {
		return nil, errors.New("单次最多发送1000条")
	}

	var records []*model.SmsRecord
	paramsJSON, _ := json.Marshal(params)

	// 批量创建记录
	for _, mobile := range mobiles {
		record := &model.SmsRecord{
			AppID:      appID,
			Mobile:     mobile,
			Content:    content,
			TemplateID: templateID,
			Params:     string(paramsJSON),
			Provider:   s.provider.Name(),
			Status:     model.SmsStatusPending,
			IP:         ip,
		}
		records = append(records, record)
	}

	if err := model.BatchCreateSmsRecords(records); err != nil {
		return nil, err
	}

	// 异步发送
	go s.processBatchSend(records, content, templateID, params)

	return records, nil
}

// processBatchSend 异步处理批量发送
func (s *SmsService) processBatchSend(records []*model.SmsRecord, content, templateID string, params map[string]string) {
	for _, record := range records {
		req := &SmsSendRequest{
			Mobile:     record.Mobile,
			Content:    content,
			TemplateID: templateID,
			Params:     params,
		}

		record.Status = model.SmsStatusSending
		_ = model.UpdateSmsRecord(record)

		start := time.Now()
		resp, err := s.provider.Send(context.Background(), req)
		cost := int(time.Since(start).Milliseconds())

		now := time.Now()
		record.Cost = cost
		record.SentAt = &now

		if err != nil {
			record.Status = model.SmsStatusFailed
			record.ErrorMsg = err.Error()
		} else if !resp.Success {
			record.Status = model.SmsStatusFailed
			record.ErrorMsg = resp.ErrorMsg
		} else {
			record.Status = model.SmsStatusSuccess
			record.SendID = resp.SendID
		}

		_ = model.UpdateSmsRecord(record)

		// 简单限速，避免请求过快
		time.Sleep(50 * time.Millisecond)
	}
}

// GetRecordList 获取发送记录
func (s *SmsService) GetRecordList(appID string, page, pageSize int, mobile string, status int8, startTime, endTime *time.Time) ([]model.SmsRecord, int64, error) {
	return model.GetSmsRecordList(page, pageSize, appID, mobile, status, startTime, endTime)
}

// ========== 应用管理 ==========

// CreateApp 创建应用
func (s *SmsService) CreateApp(appName, ipWhiteList, remark string, rateLimit, dayLimit int) (*model.SmsApp, error) {
	app := &model.SmsApp{
		AppID:       generateAppID(),
		AppKey:      generateAppKey(),
		AppName:     appName,
		IPWhiteList: ipWhiteList,
		RateLimit:   rateLimit,
		DayLimit:    dayLimit,
		Status:      1,
		Remark:      remark,
	}

	if app.RateLimit <= 0 {
		app.RateLimit = 100
	}
	if app.DayLimit <= 0 {
		app.DayLimit = 10000
	}

	if err := model.CreateSmsApp(app); err != nil {
		return nil, err
	}

	return app, nil
}

// GetApp 获取应用
func (s *SmsService) GetApp(appID string) (*model.SmsApp, error) {
	return model.GetSmsAppByAppID(appID)
}

// GetAppList 获取应用列表
func (s *SmsService) GetAppList(page, pageSize int, appName string, status int8) ([]model.SmsApp, int64, error) {
	return model.GetSmsAppList(page, pageSize, appName, status)
}

// UpdateApp 更新应用
func (s *SmsService) UpdateApp(app *model.SmsApp) error {
	return model.UpdateSmsApp(app)
}

// DeleteApp 删除应用
func (s *SmsService) DeleteApp(id uint) error {
	return model.DeleteSmsApp(id)
}

// ResetAppKey 重置密钥
func (s *SmsService) ResetAppKey(id uint) (string, error) {
	var app model.SmsApp
	if err := database.DB.First(&app, id).Error; err != nil {
		return "", err
	}

	newKey := generateAppKey()
	app.AppKey = newKey
	if err := database.DB.Save(&app).Error; err != nil {
		return "", err
	}

	return newKey, nil
}

// ========== 签名验证 ==========

// ValidateSignature 验证签名
// 签名算法: HMAC-SHA256(appId + timestamp + nonce, appKey)
func (s *SmsService) ValidateSignature(appID, timestamp, nonce, signature string) (*model.SmsApp, error) {
	app, err := model.GetSmsAppByAppID(appID)
	if err != nil {
		return nil, errors.New("应用不存在或已禁用")
	}

	// 验证时间戳（5分钟有效）
	ts, err := parseTimestamp(timestamp)
	if err != nil {
		return nil, errors.New("时间戳格式错误")
	}
	if time.Since(ts) > 5*time.Minute {
		return nil, errors.New("请求已过期")
	}

	// 计算签名
	data := appID + timestamp + nonce
	expectedSign := computeHMAC(data, app.AppKey)
	if signature != expectedSign {
		return nil, errors.New("签名验证失败")
	}

	return app, nil
}

// ValidateIPWhiteList 验证 IP 白名单
func (s *SmsService) ValidateIPWhiteList(app *model.SmsApp, clientIP string) bool {
	if app.IPWhiteList == "" {
		return true // 未设置白名单则放行
	}

	ips := strings.Split(app.IPWhiteList, ",")
	for _, ip := range ips {
		if strings.TrimSpace(ip) == clientIP {
			return true
		}
	}
	return false
}

// CheckRateLimit 检查限流
func (s *SmsService) CheckRateLimit(app *model.SmsApp) error {
	// 检查每日限制
	count, err := model.GetTodaySendCount(app.AppID)
	if err != nil {
		return err
	}
	if count >= int64(app.DayLimit) {
		return errors.New("已超过每日发送限制")
	}

	// TODO: 可以添加每分钟限流，使用 Redis 实现
	return nil
}

// ========== 辅助函数 ==========

func generateAppID() string {
	return fmt.Sprintf("app_%s", strings.ReplaceAll(uuid.New().String()[:8], "-", ""))
}

func generateAppKey() string {
	return uuid.New().String() + uuid.New().String()[:8]
}

func computeHMAC(data, key string) string {
	h := hmac.New(sha256.New, []byte(key))
	h.Write([]byte(data))
	return hex.EncodeToString(h.Sum(nil))
}

func parseTimestamp(ts string) (time.Time, error) {
	// 支持 Unix 时间戳（秒）
	var timestamp int64
	if _, err := fmt.Sscanf(ts, "%d", &timestamp); err != nil {
		return time.Time{}, err
	}
	return time.Unix(timestamp, 0), nil
}

// ========== Mock 实现（用于测试）==========

type MockSmsProvider struct{}

func (m *MockSmsProvider) Name() string {
	return "mock"
}

func (m *MockSmsProvider) Send(ctx context.Context, req *SmsSendRequest) (*SmsSendResponse, error) {
	// 模拟发送，直接返回成功
	logger.Info("Mock SMS send",
		slog.String("mobile", req.Mobile),
		slog.String("content", req.Content),
		slog.String("templateId", req.TemplateID),
	)

	return &SmsSendResponse{
		SendID:  fmt.Sprintf("mock_%d", time.Now().UnixNano()),
		Success: true,
	}, nil
}
