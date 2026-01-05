package service

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"goboot/pkg/logger"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// SubMailProvider SUBMAIL 国际短信服务商
type SubMailProvider struct {
	AppID     string // 应用ID
	AppKey    string // 应用密钥
	SignType  string // 签名类型: normal, md5, sha1
	Sender    string // 发送者名称
	APIUrl    string // API地址
}

// SubMailConfig SUBMAIL 配置
type SubMailConfig struct {
	AppID    string `json:"appId"`
	AppKey   string `json:"appKey"`
	SignType string `json:"signType"` // normal, md5, sha1
	Sender   string `json:"sender"`
}

// NewSubMailProvider 创建 SUBMAIL Provider
func NewSubMailProvider(cfg *SubMailConfig) *SubMailProvider {
	signType := cfg.SignType
	if signType == "" {
		signType = "normal"
	}

	return &SubMailProvider{
		AppID:    cfg.AppID,
		AppKey:   cfg.AppKey,
		SignType: signType,
		Sender:   cfg.Sender,
		APIUrl:   "https://api-v4.mysubmail.com/internationalsms/send.json",
	}
}

func (p *SubMailProvider) Name() string {
	return "submail"
}

// Send 发送短信
func (p *SubMailProvider) Send(ctx context.Context, req *SmsSendRequest) (*SmsSendResponse, error) {
	// 构建请求参数
	params := map[string]string{
		"appid":   p.AppID,
		"to":      p.formatMobile(req.Mobile),
		"content": p.buildContent(req),
	}

	if p.Sender != "" {
		params["sender"] = p.Sender
	}

	// 生成签名
	signature := p.generateSignature(params)
	params["signature"] = signature
	params["sign_type"] = p.SignType

	// 发送请求
	resp, err := p.doRequest(ctx, params)
	if err != nil {
		return nil, err
	}

	return resp, nil
}

// formatMobile 格式化手机号为 E.164 格式
func (p *SubMailProvider) formatMobile(mobile string) string {
	// 如果已经是 E.164 格式（以+开头），直接返回
	if strings.HasPrefix(mobile, "+") {
		return mobile
	}
	// 中国手机号默认加 +86
	if len(mobile) == 11 && (strings.HasPrefix(mobile, "1")) {
		return "+86" + mobile
	}
	// 其他情况直接加 +
	return "+" + mobile
}

// buildContent 构建短信内容
func (p *SubMailProvider) buildContent(req *SmsSendRequest) string {
	content := req.Content

	// 如果有模板参数，进行替换
	if req.Params != nil && len(req.Params) > 0 {
		for key, value := range req.Params {
			placeholder := fmt.Sprintf("@var(%s)", key)
			content = strings.ReplaceAll(content, placeholder, value)
			// 也支持 {key} 格式
			placeholder2 := fmt.Sprintf("{%s}", key)
			content = strings.ReplaceAll(content, placeholder2, value)
		}
	}

	return content
}

// generateSignature 生成签名
func (p *SubMailProvider) generateSignature(params map[string]string) string {
	switch p.SignType {
	case "md5":
		return p.signMD5(params)
	case "sha1":
		return p.signSHA1(params)
	default:
		// normal 模式直接使用 appKey
		return p.AppKey
	}
}

// signMD5 MD5 签名
// 签名算法: MD5(appid + appkey + 其他参数按key排序拼接)
func (p *SubMailProvider) signMD5(params map[string]string) string {
	str := p.buildSignString(params)
	hash := md5.Sum([]byte(str))
	return hex.EncodeToString(hash[:])
}

// signSHA1 SHA1 签名
func (p *SubMailProvider) signSHA1(params map[string]string) string {
	str := p.buildSignString(params)
	hash := sha1.Sum([]byte(str))
	return hex.EncodeToString(hash[:])
}

// buildSignString 构建签名字符串
func (p *SubMailProvider) buildSignString(params map[string]string) string {
	// 获取所有key并排序
	var keys []string
	for k := range params {
		if k != "signature" && k != "sign_type" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	// 拼接: appid={appid}&appkey={appkey}&to={to}&content={content}...
	var parts []string
	parts = append(parts, fmt.Sprintf("appid=%s", p.AppID))
	parts = append(parts, fmt.Sprintf("appkey=%s", p.AppKey))
	for _, k := range keys {
		if k != "appid" {
			parts = append(parts, fmt.Sprintf("%s=%s", k, params[k]))
		}
	}

	return strings.Join(parts, "&")
}

// SubMailResponse SUBMAIL API 响应
type SubMailResponse struct {
	Status  string  `json:"status"`
	SendID  string  `json:"send_id"`
	Fee     float64 `json:"fee"`
	Balance float64 `json:"account_balance"`
	Code    string  `json:"code"`
	Msg     string  `json:"msg"`
}

// doRequest 发送 HTTP 请求
func (p *SubMailProvider) doRequest(ctx context.Context, params map[string]string) (*SmsSendResponse, error) {
	// 构建表单数据
	formData := url.Values{}
	for k, v := range params {
		formData.Set(k, v)
	}

	// 创建请求
	reqBody := strings.NewReader(formData.Encode())
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.APIUrl, reqBody)
	if err != nil {
		return nil, fmt.Errorf("创建请求失败: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	// 发送请求
	client := &http.Client{Timeout: 30 * time.Second}
	httpResp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("发送请求失败: %w", err)
	}
	defer httpResp.Body.Close()

	// 读取响应
	body, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}

	logger.Debug("SUBMAIL response",
		slog.String("body", string(body)),
		slog.Int("status", httpResp.StatusCode),
	)

	// 解析响应
	var resp SubMailResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("解析响应失败: %w", err)
	}

	// 检查结果
	if resp.Status == "success" {
		return &SmsSendResponse{
			SendID:  resp.SendID,
			Success: true,
		}, nil
	}

	// 失败
	errMsg := resp.Msg
	if errMsg == "" {
		errMsg = fmt.Sprintf("发送失败，错误码: %s", resp.Code)
	}

	return &SmsSendResponse{
		Success:  false,
		ErrorMsg: errMsg,
	}, errors.New(errMsg)
}

// ========== 初始化辅助函数 ==========

// InitSubMailProvider 从配置初始化 SUBMAIL Provider
func InitSubMailProvider(appID, appKey, signType, sender string) *SubMailProvider {
	return NewSubMailProvider(&SubMailConfig{
		AppID:    appID,
		AppKey:   appKey,
		SignType: signType,
		Sender:   sender,
	})
}
