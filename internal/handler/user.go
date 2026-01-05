package handler

import (
	"fmt"
	"goboot/internal/model"
	"goboot/internal/service"
	"goboot/pkg/response"
	"goboot/pkg/validator"
	"strconv"

	"github.com/gin-gonic/gin"
)

type UserHandler struct {
	userService  *service.UserService
	auditService *service.AuditService
}

func NewUserHandler() *UserHandler {
	return &UserHandler{
		userService:  service.NewUserService(),
		auditService: service.NewAuditService(),
	}
}

type RegisterRequest struct {
	Username string `json:"username" validate:"required,min=3,max=50" label:"用户名"`
	Password string `json:"password" validate:"required,min=6,max=20" label:"密码"`
	Nickname string `json:"nickname" label:"昵称"`
	Phone    string `json:"phone" validate:"phone" label:"手机号"`
	Email    string `json:"email" validate:"email" label:"邮箱"`
}

type LoginRequest struct {
	Username string `json:"username" validate:"required" label:"用户名"`
	Password string `json:"password" validate:"required" label:"密码"`
}

func (h *UserHandler) Register(c *gin.Context) {
	var req RegisterRequest
	if !validator.BindAndValidate(c, &req) {
		return
	}

	user, err := h.userService.Register(req.Username, req.Password, req.Nickname, req.Phone, req.Email)
	if err != nil {
		h.auditService.LogFail(c, model.ActionRegister, model.ModuleAuth, req.Username, err.Error())
		response.Fail(c, err.Error())
		return
	}

	h.auditService.LogSuccess(c, model.ActionRegister, model.ModuleAuth, req.Username, "用户注册成功")
	response.SuccessWithMessage(c, "注册成功", user)
}

func (h *UserHandler) Login(c *gin.Context) {
	var req LoginRequest
	if !validator.BindAndValidate(c, &req) {
		return
	}

	tokenPair, user, err := h.userService.Login(req.Username, req.Password)
	if err != nil {
		h.auditService.LogFail(c, model.ActionLogin, model.ModuleAuth, req.Username, err.Error())
		response.Fail(c, err.Error())
		return
	}

	// 登录成功后设置用户信息用于审计日志
	c.Set("userID", user.ID)
	c.Set("username", user.Username)
	h.auditService.LogSuccess(c, model.ActionLogin, model.ModuleAuth, req.Username, "用户登录成功")

	response.Success(c, gin.H{
		"accessToken":  tokenPair.AccessToken,
		"refreshToken": tokenPair.RefreshToken,
		"expiresIn":    tokenPair.ExpiresIn,
		"user":         user,
	})
}

type RefreshTokenRequest struct {
	RefreshToken string `json:"refreshToken" validate:"required" label:"刷新令牌"`
}

func (h *UserHandler) RefreshToken(c *gin.Context) {
	var req RefreshTokenRequest
	if !validator.BindAndValidate(c, &req) {
		return
	}

	tokenPair, err := h.userService.RefreshToken(req.RefreshToken)
	if err != nil {
		response.Unauthorized(c, err.Error())
		return
	}

	response.Success(c, gin.H{
		"accessToken":  tokenPair.AccessToken,
		"refreshToken": tokenPair.RefreshToken,
		"expiresIn":    tokenPair.ExpiresIn,
	})
}

func (h *UserHandler) GetProfile(c *gin.Context) {
	userID := c.MustGet("userID").(uint)
	user, err := h.userService.GetUserByID(userID)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}

	response.Success(c, user)
}

type UpdateProfileRequest struct {
	Nickname string `json:"nickname"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
	Avatar   string `json:"avatar"`
}

func (h *UserHandler) UpdateProfile(c *gin.Context) {
	userID := c.MustGet("userID").(uint)
	var req UpdateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误: "+err.Error())
		return
	}

	user, err := h.userService.UpdateProfile(userID, req.Nickname, req.Phone, req.Email, req.Avatar)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}

	response.Success(c, user)
}

type ChangePasswordRequest struct {
	OldPassword string `json:"oldPassword" validate:"required" label:"原密码"`
	NewPassword string `json:"newPassword" validate:"required,min=6,max=20" label:"新密码"`
}

func (h *UserHandler) ChangePassword(c *gin.Context) {
	userID := c.MustGet("userID").(uint)
	var req ChangePasswordRequest
	if !validator.BindAndValidate(c, &req) {
		return
	}

	err := h.userService.ChangePassword(userID, req.OldPassword, req.NewPassword)
	if err != nil {
		h.auditService.LogFail(c, model.ActionChangePassword, model.ModuleUser, fmt.Sprintf("%d", userID), err.Error())
		response.Fail(c, err.Error())
		return
	}

	h.auditService.LogSuccess(c, model.ActionChangePassword, model.ModuleUser, fmt.Sprintf("%d", userID), "用户修改密码")
	response.SuccessWithMessage(c, "密码修改成功", nil)
}

type LogoutRequest struct {
	RefreshToken string `json:"refreshToken"`
}

func (h *UserHandler) Logout(c *gin.Context) {
	userID, _ := c.Get("userID")
	uid, _ := userID.(uint)

	// 获取access token
	accessToken := c.GetHeader("Authorization")
	if len(accessToken) > 7 {
		accessToken = accessToken[7:] // 去掉 "Bearer "
	}

	// 获取refresh token
	var req LogoutRequest
	_ = c.ShouldBindJSON(&req)

	if err := h.userService.Logout(uid, accessToken, req.RefreshToken); err != nil {
		response.Fail(c, err.Error())
		return
	}

	h.auditService.LogSuccess(c, model.ActionLogout, model.ModuleAuth, fmt.Sprintf("%d", uid), "用户退出登录")
	response.SuccessWithMessage(c, "退出成功", nil)
}

// ==================== 管理员用户管理 ====================

type AdminUserListRequest struct {
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
	Username string `json:"username"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
	Status   int8   `json:"status"`
}

type AdminCreateUserRequest struct {
	Username string `json:"username" validate:"required,min=3,max=50" label:"用户名"`
	Password string `json:"password" validate:"required,min=6,max=20" label:"密码"`
	Nickname string `json:"nickname" label:"昵称"`
	Phone    string `json:"phone" validate:"phone" label:"手机号"`
	Email    string `json:"email" validate:"email" label:"邮箱"`
	Role     int8   `json:"role" label:"角色"`
	Status   int8   `json:"status" label:"状态"`
}

type AdminUpdateUserRequest struct {
	ID       uint   `json:"id" validate:"required" label:"用户ID"`
	Nickname string `json:"nickname" label:"昵称"`
	Phone    string `json:"phone" validate:"phone" label:"手机号"`
	Email    string `json:"email" validate:"email" label:"邮箱"`
	Avatar   string `json:"avatar" label:"头像"`
	Role     int8   `json:"role" label:"角色"`
	Status   int8   `json:"status" label:"状态"`
}

type AdminUserIDRequest struct {
	ID uint `json:"id" validate:"required" label:"用户ID"`
}

type AdminResetPasswordRequest struct {
	ID          uint   `json:"id" validate:"required" label:"用户ID"`
	NewPassword string `json:"newPassword" validate:"required,min=6,max=20" label:"新密码"`
}

type AdminUpdateStatusRequest struct {
	ID     uint `json:"id" validate:"required" label:"用户ID"`
	Status int8 `json:"status" label:"状态"`
}

// AdminGetUserList 获取用户列表
func (h *UserHandler) AdminGetUserList(c *gin.Context) {
	var req AdminUserListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		req.Page = 1
		req.PageSize = 10
		req.Status = -1
	}

	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 {
		req.PageSize = 10
	}

	users, total, err := h.userService.AdminGetUserList(req.Page, req.PageSize, req.Username, req.Phone, req.Email, req.Status)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}

	response.SuccessWithPage(c, users, total, req.Page, req.PageSize)
}

// AdminCreateUser 创建用户
func (h *UserHandler) AdminCreateUser(c *gin.Context) {
	var req AdminCreateUserRequest
	if !validator.BindAndValidate(c, &req) {
		return
	}

	// 默认状态为启用
	if req.Status == 0 {
		req.Status = 1
	}

	user, err := h.userService.AdminCreateUser(req.Username, req.Password, req.Nickname, req.Phone, req.Email, req.Role, req.Status)
	if err != nil {
		h.auditService.LogFail(c, model.ActionCreateUser, model.ModuleAdmin, req.Username, err.Error())
		response.Fail(c, err.Error())
		return
	}

	h.auditService.LogSuccess(c, model.ActionCreateUser, model.ModuleAdmin, req.Username, fmt.Sprintf("创建用户: %s", req.Username))
	response.Success(c, user)
}

// AdminUpdateUser 更新用户
func (h *UserHandler) AdminUpdateUser(c *gin.Context) {
	var req AdminUpdateUserRequest
	if !validator.BindAndValidate(c, &req) {
		return
	}

	user, err := h.userService.AdminUpdateUser(req.ID, req.Nickname, req.Phone, req.Email, req.Avatar, req.Role, req.Status)
	if err != nil {
		h.auditService.LogFail(c, model.ActionUpdateUser, model.ModuleAdmin, fmt.Sprintf("%d", req.ID), err.Error())
		response.Fail(c, err.Error())
		return
	}

	h.auditService.LogSuccess(c, model.ActionUpdateUser, model.ModuleAdmin, fmt.Sprintf("%d", req.ID), fmt.Sprintf("更新用户ID: %d", req.ID))
	response.Success(c, user)
}

// AdminDeleteUser 删除用户
func (h *UserHandler) AdminDeleteUser(c *gin.Context) {
	var req AdminUserIDRequest
	if !validator.BindAndValidate(c, &req) {
		return
	}

	if err := h.userService.AdminDeleteUser(req.ID); err != nil {
		h.auditService.LogFail(c, model.ActionDeleteUser, model.ModuleAdmin, fmt.Sprintf("%d", req.ID), err.Error())
		response.Fail(c, err.Error())
		return
	}

	h.auditService.LogSuccess(c, model.ActionDeleteUser, model.ModuleAdmin, fmt.Sprintf("%d", req.ID), fmt.Sprintf("删除用户ID: %d", req.ID))
	response.SuccessWithMessage(c, "删除成功", nil)
}

// AdminGetUserDetail 获取用户详情
func (h *UserHandler) AdminGetUserDetail(c *gin.Context) {
	idStr := c.Query("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil || id == 0 {
		response.Fail(c, "参数错误: id必须为有效数字")
		return
	}

	user, err := h.userService.GetUserByID(uint(id))
	if err != nil {
		response.Fail(c, err.Error())
		return
	}

	response.Success(c, user)
}

// AdminResetPassword 重置用户密码
func (h *UserHandler) AdminResetPassword(c *gin.Context) {
	var req AdminResetPasswordRequest
	if !validator.BindAndValidate(c, &req) {
		return
	}

	if err := h.userService.AdminResetPassword(req.ID, req.NewPassword); err != nil {
		h.auditService.LogFail(c, model.ActionResetPassword, model.ModuleAdmin, fmt.Sprintf("%d", req.ID), err.Error())
		response.Fail(c, err.Error())
		return
	}

	h.auditService.LogSuccess(c, model.ActionResetPassword, model.ModuleAdmin, fmt.Sprintf("%d", req.ID), fmt.Sprintf("重置用户密码ID: %d", req.ID))
	response.SuccessWithMessage(c, "密码重置成功", nil)
}

// AdminUpdateUserStatus 更新用户状态
func (h *UserHandler) AdminUpdateUserStatus(c *gin.Context) {
	var req AdminUpdateStatusRequest
	if !validator.BindAndValidate(c, &req) {
		return
	}

	if err := h.userService.AdminUpdateUserStatus(req.ID, req.Status); err != nil {
		h.auditService.LogFail(c, model.ActionUpdateStatus, model.ModuleAdmin, fmt.Sprintf("%d", req.ID), err.Error())
		response.Fail(c, err.Error())
		return
	}

	statusText := "禁用"
	if req.Status == 1 {
		statusText = "启用"
	}
	h.auditService.LogSuccess(c, model.ActionUpdateStatus, model.ModuleAdmin, fmt.Sprintf("%d", req.ID), fmt.Sprintf("更新用户状态为%s, ID: %d", statusText, req.ID))
	response.SuccessWithMessage(c, "状态更新成功", nil)
}
