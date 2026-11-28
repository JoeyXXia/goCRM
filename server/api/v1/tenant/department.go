package tenant

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	service "github.com/flipped-aurora/gin-vue-admin/server/service/tenant"
	"github.com/gin-gonic/gin"
	mysql "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const requestTenantKey = "dealflow.tenant"

type DepartmentAPI struct {
	DB func() *gorm.DB
}

type tenantRequest struct {
	service *service.Service
	scope   service.TenantContext
}

type RenameDepartmentInput struct {
	Name string `json:"name" binding:"required" maxLength:"128"`
}

func RequestID(c *gin.Context) {
	id := uuid.NewString()
	c.Header("X-Request-ID", id)
	c.Request = c.Request.WithContext(service.WithRequestID(c.Request.Context(), id))
}

func authenticatedUserID(c *gin.Context) uint64 {
	value, _ := c.Get("claims")
	claims, ok := value.(*request.CustomClaims)
	if !ok || claims == nil || claims.BaseClaims.ID == 0 {
		fail(c, http.StatusUnauthorized, "登录身份无效")
		return 0
	}
	return uint64(claims.BaseClaims.ID)
}

func (api DepartmentAPI) ResolveTenant(c *gin.Context) {
	api.resolveTenant(c, false)
}

// ResolveTenantQuery is used only by CRM endpoints with explicit query DTO validation.
func (api DepartmentAPI) ResolveTenantQuery(c *gin.Context) {
	api.resolveTenant(c, true)
}

func (api DepartmentAPI) resolveTenant(c *gin.Context, allowQuery bool) {
	userID := authenticatedUserID(c)
	if userID == 0 {
		return
	}
	ids := c.Request.Header.Values("X-Tenant-ID")
	if len(ids) != 1 {
		fail(c, http.StatusBadRequest, "需要一个 X-Tenant-ID 请求头")
		return
	}
	id, err := strconv.ParseUint(ids[0], 10, 64)
	if err != nil || id == 0 || (!allowQuery && c.Request.URL.RawQuery != "") {
		fail(c, http.StatusBadRequest, "租户选择或请求参数无效")
		return
	}
	svc := service.New(api.DB())
	scope, err := svc.ResolveTenant(c.Request.Context(), userID, id)
	if err != nil {
		failService(c, err)
		return
	}
	c.Set(requestTenantKey, tenantRequest{service: svc, scope: scope})
}

// Workspaces lists the authenticated account's active tenant memberships.
// @Tags DealFlow
// @Summary 查询当前账号可选的企业工作台
// @Security ApiKeyAuth
// @Produce json
// @Success 200 {object} response.Response{data=[]tenant.Workspace}
// @Failure 400,401,403,500 {object} response.Response
// @Header all {string} X-Request-ID "服务端请求 ID"
// @Router /dealflow/workspaces [get]
func (api DepartmentAPI) Workspaces(c *gin.Context) {
	userID := authenticatedUserID(c)
	if userID == 0 {
		return
	}
	if len(c.Request.Header.Values("X-Tenant-ID")) != 0 || c.Request.URL.RawQuery != "" {
		fail(c, http.StatusBadRequest, "工作台列表不接收租户选择或查询参数")
		return
	}
	items, err := service.New(api.DB()).Workspaces(c.Request.Context(), userID)
	if err != nil {
		failService(c, err)
		return
	}
	response.OkWithData(items, c)
}

// Menu returns the current enterprise menu and its allowed controls.
// @Tags DealFlow
// @Summary 查询当前租户的可见菜单和操作
// @Security ApiKeyAuth
// @Produce json
// @Param X-Tenant-ID header string true "当前租户 ID"
// @Success 200 {object} response.Response{data=[]tenant.MenuItem}
// @Failure 400,401,403,500 {object} response.Response
// @Header all {string} X-Request-ID "服务端请求 ID"
// @Router /dealflow/menu [get]
func (api DepartmentAPI) Menu(c *gin.Context) {
	req, ok := resolvedRequest(c)
	if !ok {
		return
	}
	items, err := req.service.Menu(req.scope)
	if err != nil {
		failService(c, err)
		return
	}
	response.OkWithData(items, c)
}

// Department returns a department in the selected tenant.
// @Tags DealFlow
// @Summary 查询当前租户内的部门
// @Security ApiKeyAuth
// @Produce json
// @Param X-Tenant-ID header string true "当前租户 ID"
// @Param id path string true "部门 ID"
// @Success 200 {object} response.Response{data=tenant.Department}
// @Failure 400,401,403,404,500 {object} response.Response
// @Header all {string} X-Request-ID "服务端请求 ID"
// @Router /dealflow/departments/{id} [get]
func (api DepartmentAPI) Department(c *gin.Context) {
	req, id, ok := departmentRequest(c)
	if !ok {
		return
	}
	row, err := req.service.Department(c.Request.Context(), req.scope, id)
	if err != nil {
		failService(c, err)
		return
	}
	response.OkWithData(row, c)
}

// RenameDepartment updates only the name of a department in the selected tenant.
// @Tags DealFlow
// @Summary 当前租户管理员修改部门名称
// @Security ApiKeyAuth
// @Accept json
// @Produce json
// @Param X-Tenant-ID header string true "当前租户 ID"
// @Param id path string true "部门 ID"
// @Param input body RenameDepartmentInput true "部门名称"
// @Success 200 {object} response.Response
// @Failure 400,401,403,404,500 {object} response.Response
// @Header all {string} X-Request-ID "服务端请求 ID"
// @Router /dealflow/departments/{id} [patch]
func (api DepartmentAPI) RenameDepartment(c *gin.Context) {
	req, id, ok := departmentRequest(c)
	if !ok {
		return
	}
	var input RenameDepartmentInput
	body := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	body.DisallowUnknownFields()
	if err := body.Decode(&input); err != nil || body.Decode(new(json.RawMessage)) != io.EOF {
		fail(c, http.StatusBadRequest, "请求体只能包含部门名称")
		return
	}
	if err := req.service.RenameDepartment(c.Request.Context(), req.scope, id, input.Name); err != nil {
		failService(c, err)
		return
	}
	response.Ok(c)
}

func departmentRequest(c *gin.Context) (tenantRequest, uint64, bool) {
	req, ok := resolvedRequest(c)
	if !ok {
		return req, 0, false
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		fail(c, http.StatusBadRequest, "资源 ID 无效")
		return req, 0, false
	}
	return req, id, true
}

func resolvedRequest(c *gin.Context) (tenantRequest, bool) {
	state, _ := c.Get(requestTenantKey)
	req, ok := state.(tenantRequest)
	if !ok {
		failService(c, service.ErrTenantDenied)
	}
	return req, ok
}

func failService(c *gin.Context, err error) {
	var dbError *mysql.MySQLError
	if errors.As(err, &dbError) && (dbError.Number == 1062 || dbError.Number == 1451 || dbError.Number == 1452 || dbError.Number == 1216 || dbError.Number == 1217) {
		fail(c, http.StatusConflict, "记录存在关联或编号冲突")
		return
	}
	switch {
	case errors.Is(err, service.ErrOpportunityNotFound):
		fail(c, http.StatusNotFound, "商机不存在")
	case errors.Is(err, service.ErrOpportunityConflict):
		fail(c, http.StatusConflict, "阶段转换不允许或版本已变化，请刷新后重试")
	case errors.Is(err, service.ErrCustomerHasOpportunities):
		fail(c, http.StatusConflict, "客户已有商机，保留客户及历史")
	case errors.Is(err, service.ErrCustomerHasHistory):
		fail(c, http.StatusConflict, "客户已有跟进记录，保留客户及历史")
	case errors.Is(err, service.ErrCRMInput):
		fail(c, http.StatusBadRequest, "客户或联系人参数无效")
	case errors.Is(err, service.ErrCustomerNotFound):
		fail(c, http.StatusNotFound, "客户不存在")
	case errors.Is(err, service.ErrContactNotFound):
		fail(c, http.StatusNotFound, "联系人不存在")
	case errors.Is(err, service.ErrCustomerHasContacts):
		fail(c, http.StatusConflict, "请先移除客户联系人")
	case errors.Is(err, service.ErrOrganizationInput), errors.Is(err, service.ErrAccountUnavailable):
		fail(c, http.StatusBadRequest, "组织参数无效")
	case errors.Is(err, service.ErrOrganizationConflict):
		fail(c, http.StatusConflict, "部门存在依赖、形成循环或最后管理员不可移除")
	case errors.Is(err, service.ErrMemberNotFound):
		fail(c, http.StatusNotFound, "成员不存在")
	case errors.Is(err, service.ErrTenantDenied):
		fail(c, http.StatusForbidden, "租户权限不足")
	case errors.Is(err, service.ErrDepartmentNotFound):
		fail(c, http.StatusNotFound, "部门不存在")
	case errors.Is(err, service.ErrInvalidName):
		fail(c, http.StatusBadRequest, "部门名称须为 1 至 128 个字符")
	default:
		fail(c, http.StatusInternalServerError, "租户操作失败")
	}
}

func fail(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, response.Response{Code: response.ERROR, Data: nil, Msg: message})
}
