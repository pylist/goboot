package handler

import (
	"goboot/internal/model"
	"goboot/internal/service"
	"goboot/pkg/response"
	"time"

	"github.com/gin-gonic/gin"
)

type SmsHandler struct {
	smsService   *service.SmsService
	auditService *service.AuditService
}

func NewSmsHandler() *SmsHandler {
	return &SmsHandler{
		smsService:   service.NewSmsService(),
		auditService: service.NewAuditService(),
	}
}

// ==================== 对外 API 接口 ====================

// SendSingleRequest 单条发送请求
type SendSingleRequest struct {
	Mobile     string            `json:"mobile" binding:"required"`
	Content    string            `json:"content"`
	TemplateID string            `json:"templateId"`
	Params     map[string]string `json:"params"`
}

// SendSingle 发送单条短信
// @Summary 发送单条短信
// @Description 发送单条短信，支持内容发送或模板发送
// @Tags 短信API
// @Accept json
// @Produce json
// @Param X-App-Id header string true "应用ID"
// @Param X-Timestamp header string true "时间戳"
// @Param X-Nonce header string true "随机串"
// @Param X-Signature header string true "签名"
// @Param body body SendSingleRequest true "发送参数"
// @Success 200 {object} response.Response
// @Router /sms/send [post]
func (h *SmsHandler) SendSingle(c *gin.Context) {
	var req SendSingleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误: "+err.Error())
		return
	}

	if req.Content == "" && req.TemplateID == "" {
		response.Fail(c, "content 和 templateId 不能同时为空")
		return
	}

	appID := c.GetString("smsAppID")
	clientIP := c.ClientIP()

	sendReq := &service.SmsSendRequest{
		Mobile:     req.Mobile,
		Content:    req.Content,
		TemplateID: req.TemplateID,
		Params:     req.Params,
	}

	record, err := h.smsService.SendSingle(appID, sendReq, clientIP)
	if err != nil {
		response.Fail(c, "发送失败: "+err.Error())
		return
	}

	response.Success(c, gin.H{
		"recordId": record.ID,
		"sendId":   record.SendID,
		"status":   record.Status,
		"mobile":   record.Mobile,
	})
}

// SendBatchRequest 批量发送请求
type SendBatchRequest struct {
	Mobiles    []string          `json:"mobiles" binding:"required"`
	Content    string            `json:"content"`
	TemplateID string            `json:"templateId"`
	Params     map[string]string `json:"params"`
}

// SendBatch 批量发送短信
// @Summary 批量发送短信
// @Description 批量发送相同内容的短信，最多1000条
// @Tags 短信API
// @Accept json
// @Produce json
// @Param X-App-Id header string true "应用ID"
// @Param X-Timestamp header string true "时间戳"
// @Param X-Nonce header string true "随机串"
// @Param X-Signature header string true "签名"
// @Param body body SendBatchRequest true "批量发送参数"
// @Success 200 {object} response.Response
// @Router /sms/batch [post]
func (h *SmsHandler) SendBatch(c *gin.Context) {
	var req SendBatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误: "+err.Error())
		return
	}

	if req.Content == "" && req.TemplateID == "" {
		response.Fail(c, "content 和 templateId 不能同时为空")
		return
	}

	if len(req.Mobiles) == 0 {
		response.Fail(c, "手机号列表不能为空")
		return
	}

	appID := c.GetString("smsAppID")
	clientIP := c.ClientIP()

	records, err := h.smsService.SendBatch(appID, req.Mobiles, req.Content, req.TemplateID, req.Params, clientIP)
	if err != nil {
		response.Fail(c, "发送失败: "+err.Error())
		return
	}

	var recordIDs []uint
	for _, r := range records {
		recordIDs = append(recordIDs, r.ID)
	}

	response.Success(c, gin.H{
		"total":     len(records),
		"recordIds": recordIDs,
		"message":   "已提交发送任务",
	})
}

// QueryRecordRequest 查询记录请求
type QueryRecordRequest struct {
	Page      int    `form:"page"`
	PageSize  int    `form:"pageSize"`
	Mobile    string `form:"mobile"`
	Status    int8   `form:"status" binding:"-"`
	StartTime string `form:"startTime"`
	EndTime   string `form:"endTime"`
}

// QueryRecords 查询发送记录
// @Summary 查询发送记录
// @Description 查询短信发送记录
// @Tags 短信API
// @Accept json
// @Produce json
// @Param X-App-Id header string true "应用ID"
// @Param X-Timestamp header string true "时间戳"
// @Param X-Nonce header string true "随机串"
// @Param X-Signature header string true "签名"
// @Param page query int false "页码"
// @Param pageSize query int false "每页数量"
// @Param mobile query string false "手机号"
// @Param status query int false "状态"
// @Param startTime query string false "开始时间"
// @Param endTime query string false "结束时间"
// @Success 200 {object} response.Response
// @Router /sms/records [get]
func (h *SmsHandler) QueryRecords(c *gin.Context) {
	var req QueryRecordRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		req.Page = 1
		req.PageSize = 20
		req.Status = -1
	}

	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 {
		req.PageSize = 20
	}

	appID := c.GetString("smsAppID")

	var startTime, endTime *time.Time
	if req.StartTime != "" {
		t, _ := time.ParseInLocation("2006-01-02 15:04:05", req.StartTime, time.Local)
		startTime = &t
	}
	if req.EndTime != "" {
		t, _ := time.ParseInLocation("2006-01-02 15:04:05", req.EndTime, time.Local)
		endTime = &t
	}

	records, total, err := h.smsService.GetRecordList(appID, req.Page, req.PageSize, req.Mobile, req.Status, startTime, endTime)
	if err != nil {
		response.Fail(c, "查询失败: "+err.Error())
		return
	}

	response.SuccessWithPage(c, records, total, req.Page, req.PageSize)
}

// ==================== 管理后台接口 ====================

// AdminCreateAppRequest 创建应用请求
type AdminCreateAppRequest struct {
	AppName     string `json:"appName" binding:"required"`
	IPWhiteList string `json:"ipWhiteList"`
	RateLimit   int    `json:"rateLimit"`
	DayLimit    int    `json:"dayLimit"`
	Remark      string `json:"remark"`
}

// AdminCreateApp 创建短信应用
func (h *SmsHandler) AdminCreateApp(c *gin.Context) {
	var req AdminCreateAppRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误: "+err.Error())
		return
	}

	app, err := h.smsService.CreateApp(req.AppName, req.IPWhiteList, req.Remark, req.RateLimit, req.DayLimit)
	if err != nil {
		h.auditService.LogFail(c, model.ActionCreate, "sms_app", req.AppName, err.Error())
		response.Fail(c, "创建失败: "+err.Error())
		return
	}

	h.auditService.LogSuccess(c, model.ActionCreate, "sms_app", app.AppID, "创建短信应用")
	response.Success(c, gin.H{
		"id":     app.ID,
		"appId":  app.AppID,
		"appKey": app.AppKey,
	})
}

// AdminAppListRequest 应用列表请求
type AdminAppListRequest struct {
	Page     int    `form:"page"`
	PageSize int    `form:"pageSize"`
	AppName  string `form:"appName"`
	Status   int8   `form:"status" binding:"-"`
}

// AdminGetAppList 获取应用列表
func (h *SmsHandler) AdminGetAppList(c *gin.Context) {
	var req AdminAppListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		req.Page = 1
		req.PageSize = 20
		req.Status = -1
	}

	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 {
		req.PageSize = 20
	}

	apps, total, err := h.smsService.GetAppList(req.Page, req.PageSize, req.AppName, req.Status)
	if err != nil {
		response.Fail(c, "查询失败: "+err.Error())
		return
	}

	response.SuccessWithPage(c, apps, total, req.Page, req.PageSize)
}

// AdminUpdateAppRequest 更新应用请求
type AdminUpdateAppRequest struct {
	ID          uint   `json:"id" binding:"required"`
	AppName     string `json:"appName"`
	IPWhiteList string `json:"ipWhiteList"`
	RateLimit   int    `json:"rateLimit"`
	DayLimit    int    `json:"dayLimit"`
	Status      int8   `json:"status"`
	Remark      string `json:"remark"`
}

// AdminUpdateApp 更新应用
func (h *SmsHandler) AdminUpdateApp(c *gin.Context) {
	var req AdminUpdateAppRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误: "+err.Error())
		return
	}

	app := &model.SmsApp{
		ID:          req.ID,
		AppName:     req.AppName,
		IPWhiteList: req.IPWhiteList,
		RateLimit:   req.RateLimit,
		DayLimit:    req.DayLimit,
		Status:      req.Status,
		Remark:      req.Remark,
	}

	if err := h.smsService.UpdateApp(app); err != nil {
		response.Fail(c, "更新失败: "+err.Error())
		return
	}

	h.auditService.LogSuccess(c, model.ActionUpdate, "sms_app", app.AppID, "更新短信应用")
	response.SuccessWithMessage(c, "更新成功", nil)
}

// AdminDeleteAppRequest 删除应用请求
type AdminDeleteAppRequest struct {
	ID uint `json:"id" binding:"required"`
}

// AdminDeleteApp 删除应用
func (h *SmsHandler) AdminDeleteApp(c *gin.Context) {
	var req AdminDeleteAppRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误: "+err.Error())
		return
	}

	if err := h.smsService.DeleteApp(req.ID); err != nil {
		response.Fail(c, "删除失败: "+err.Error())
		return
	}

	h.auditService.LogSuccess(c, model.ActionDelete, "sms_app", "", "删除短信应用")
	response.SuccessWithMessage(c, "删除成功", nil)
}

// AdminResetAppKeyRequest 重置密钥请求
type AdminResetAppKeyRequest struct {
	ID uint `json:"id" binding:"required"`
}

// AdminResetAppKey 重置应用密钥
func (h *SmsHandler) AdminResetAppKey(c *gin.Context) {
	var req AdminResetAppKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误: "+err.Error())
		return
	}

	newKey, err := h.smsService.ResetAppKey(req.ID)
	if err != nil {
		response.Fail(c, "重置失败: "+err.Error())
		return
	}

	h.auditService.LogSuccess(c, model.ActionUpdate, "sms_app", "", "重置短信应用密钥")
	response.Success(c, gin.H{
		"appKey": newKey,
	})
}

// AdminGetRecordList 管理员获取发送记录（可查看所有应用）
func (h *SmsHandler) AdminGetRecordList(c *gin.Context) {
	var req QueryRecordRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		req.Page = 1
		req.PageSize = 20
		req.Status = -1
	}

	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 {
		req.PageSize = 20
	}

	// 管理员可以指定 appId 查询
	appID := c.Query("appId")

	var startTime, endTime *time.Time
	if req.StartTime != "" {
		t, _ := time.ParseInLocation("2006-01-02 15:04:05", req.StartTime, time.Local)
		startTime = &t
	}
	if req.EndTime != "" {
		t, _ := time.ParseInLocation("2006-01-02 15:04:05", req.EndTime, time.Local)
		endTime = &t
	}

	records, total, err := h.smsService.GetRecordList(appID, req.Page, req.PageSize, req.Mobile, req.Status, startTime, endTime)
	if err != nil {
		response.Fail(c, "查询失败: "+err.Error())
		return
	}

	response.SuccessWithPage(c, records, total, req.Page, req.PageSize)
}
