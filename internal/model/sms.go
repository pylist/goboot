package model

import (
	"goboot/pkg/database"
	"time"

	"gorm.io/gorm"
)

// SmsApp 短信应用（API调用方）
type SmsApp struct {
	ID        uint           `json:"id" gorm:"primaryKey"`
	AppID     string         `json:"appId" gorm:"size:32;uniqueIndex;not null;comment:应用ID"`
	AppKey    string         `json:"-" gorm:"size:64;not null;comment:应用密钥"`
	AppName   string         `json:"appName" gorm:"size:100;not null;comment:应用名称"`
	IPWhiteList string       `json:"ipWhiteList" gorm:"size:500;comment:IP白名单,逗号分隔"`
	RateLimit int            `json:"rateLimit" gorm:"default:100;comment:每分钟限制次数"`
	DayLimit  int            `json:"dayLimit" gorm:"default:10000;comment:每日限制次数"`
	Status    int8           `json:"status" gorm:"default:1;comment:状态 1启用 0禁用"`
	Remark    string         `json:"remark" gorm:"size:255;comment:备注"`
	CreatedAt time.Time      `json:"createdAt"`
	UpdatedAt time.Time      `json:"updatedAt"`
	DeletedAt gorm.DeletedAt `json:"-" gorm:"index"`
}

func (SmsApp) TableName() string {
	return "sms_app"
}

// SmsRecord 短信发送记录
type SmsRecord struct {
	ID         uint      `json:"id" gorm:"primaryKey"`
	AppID      string    `json:"appId" gorm:"size:32;index;not null;comment:应用ID"`
	Mobile     string    `json:"mobile" gorm:"size:20;index;not null;comment:手机号"`
	Content    string    `json:"content" gorm:"type:text;comment:短信内容"`
	TemplateID string    `json:"templateId" gorm:"size:50;comment:模板ID"`
	Params     string    `json:"params" gorm:"size:500;comment:模板参数JSON"`
	Provider   string    `json:"provider" gorm:"size:20;comment:服务商"`
	SendID     string    `json:"sendId" gorm:"size:100;comment:服务商返回ID"`
	Status     int8      `json:"status" gorm:"default:0;index;comment:状态 0待发送 1发送中 2成功 3失败"`
	ErrorMsg   string    `json:"errorMsg" gorm:"size:255;comment:错误信息"`
	Cost       int       `json:"cost" gorm:"default:0;comment:耗时(毫秒)"`
	IP         string    `json:"ip" gorm:"size:50;comment:请求IP"`
	CreatedAt  time.Time `json:"createdAt" gorm:"index"`
	SentAt     *time.Time `json:"sentAt" gorm:"comment:发送时间"`
}

func (SmsRecord) TableName() string {
	return "sms_record"
}

// 短信状态常量
const (
	SmsStatusPending  = 0 // 待发送
	SmsStatusSending  = 1 // 发送中
	SmsStatusSuccess  = 2 // 成功
	SmsStatusFailed   = 3 // 失败
)

// ========== SmsApp CRUD ==========

func CreateSmsApp(app *SmsApp) error {
	return database.DB.Create(app).Error
}

func GetSmsAppByAppID(appID string) (*SmsApp, error) {
	var app SmsApp
	err := database.DB.Where("app_id = ? AND status = 1", appID).First(&app).Error
	return &app, err
}

func GetSmsAppList(page, pageSize int, appName string, status int8) ([]SmsApp, int64, error) {
	var apps []SmsApp
	var total int64

	query := database.DB.Model(&SmsApp{})
	if appName != "" {
		query = query.Where("app_name LIKE ?", "%"+appName+"%")
	}
	if status >= 0 {
		query = query.Where("status = ?", status)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	if err := query.Offset(offset).Limit(pageSize).Order("id DESC").Find(&apps).Error; err != nil {
		return nil, 0, err
	}

	return apps, total, nil
}

func UpdateSmsApp(app *SmsApp) error {
	return database.DB.Save(app).Error
}

func DeleteSmsApp(id uint) error {
	return database.DB.Delete(&SmsApp{}, id).Error
}

// ========== SmsRecord CRUD ==========

func CreateSmsRecord(record *SmsRecord) error {
	return database.DB.Create(record).Error
}

func BatchCreateSmsRecords(records []*SmsRecord) error {
	return database.DB.CreateInBatches(records, 100).Error
}

func UpdateSmsRecord(record *SmsRecord) error {
	return database.DB.Save(record).Error
}

func GetSmsRecordList(page, pageSize int, appID, mobile string, status int8, startTime, endTime *time.Time) ([]SmsRecord, int64, error) {
	var records []SmsRecord
	var total int64

	query := database.DB.Model(&SmsRecord{})
	if appID != "" {
		query = query.Where("app_id = ?", appID)
	}
	if mobile != "" {
		query = query.Where("mobile = ?", mobile)
	}
	if status >= 0 {
		query = query.Where("status = ?", status)
	}
	if startTime != nil {
		query = query.Where("created_at >= ?", startTime)
	}
	if endTime != nil {
		query = query.Where("created_at <= ?", endTime)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	if err := query.Offset(offset).Limit(pageSize).Order("id DESC").Find(&records).Error; err != nil {
		return nil, 0, err
	}

	return records, total, nil
}

// GetTodaySendCount 获取今日发送数量
func GetTodaySendCount(appID string) (int64, error) {
	var count int64
	today := time.Now().Format("2006-01-02")
	err := database.DB.Model(&SmsRecord{}).
		Where("app_id = ? AND DATE(created_at) = ?", appID, today).
		Count(&count).Error
	return count, err
}
