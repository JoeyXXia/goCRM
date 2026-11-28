package tenant

import (
	service "github.com/flipped-aurora/gin-vue-admin/server/service/tenant"
	"github.com/gin-gonic/gin"
	"strconv"
)

// Opportunities lists opportunities through their visible customer.
// @Tags DealFlow CRM
// @Summary 分页查询客户商机，归属继承客户
// @Security ApiKeyAuth
// @Produce json
// @Param X-Tenant-ID header string true "当前租户 ID"
// @Param id path string true "客户 ID"
// @Param page query int false "默认1"
// @Param pageSize query int false "默认20，最大100"
// @Param stage query string false "qualified/proposal/negotiation/won/lost"
// @Param keyword query string false "商机名称包含，最多128字符"
// @Success 200 {object} response.Response{data=tenant.OpportunityPage}
// @Failure 400,401,403,404,500 {object} response.Response
// @Router /dealflow/customers/{id}/opportunities [get]
func (api DepartmentAPI) Opportunities(c *gin.Context) {
	req, id, ok := departmentRequest(c)
	if !ok {
		return
	}
	values, ok := crmQuery(c, "page", "pageSize", "stage", "keyword")
	if !ok {
		return
	}
	input := service.OpportunitySearch{Page: 1, PageSize: 20, Stage: values.Get("stage"), Keyword: values.Get("keyword")}
	for _, entry := range []struct {
		key   string
		value *int
	}{{"page", &input.Page}, {"pageSize", &input.PageSize}} {
		if raw, exists := values[entry.key]; exists {
			n, err := strconv.Atoi(raw[0])
			if err != nil {
				failService(c, service.ErrCRMInput)
				return
			}
			*entry.value = n
		}
	}
	result, err := req.service.Opportunities(c.Request.Context(), req.scope, id, input)
	crmResult(c, result, err)
}

// CreateOpportunity starts a qualified opportunity with immutable initial details.
// @Tags DealFlow CRM
// @Summary 创建客户商机，金额为1至999999999999分的十进制字符串，仅CNY
// @Security ApiKeyAuth
// @Accept json
// @Produce json
// @Param X-Tenant-ID header string true "当前租户 ID"
// @Param id path string true "客户 ID"
// @Param input body tenant.OpportunityInput true "预计关闭日 YYYY-MM-DD，创建阶段固定qualified"
// @Success 200 {object} response.Response{data=tenant.OpportunityView}
// @Failure 400,401,403,404,500 {object} response.Response
// @Router /dealflow/customers/{id}/opportunities [post]
func (api DepartmentAPI) CreateOpportunity(c *gin.Context) {
	req, id, ok := departmentRequest(c)
	if !ok {
		return
	}
	var input service.OpportunityInput
	if !strictBody(c, &input, 16384) {
		return
	}
	result, err := req.service.CreateOpportunity(c.Request.Context(), req.scope, id, input)
	crmResult(c, result, err)
}

// TransitionOpportunity never creates a contract, revenue or payment.
// @Tags DealFlow CRM
// @Summary 推进商机阶段；终态需要原因；旧版本或非法转换返回409
// @Security ApiKeyAuth
// @Accept json
// @Produce json
// @Param X-Tenant-ID header string true "当前租户 ID"
// @Param id path string true "客户 ID"
// @Param opportunityId path string true "商机 ID"
// @Param input body tenant.OpportunityTransitionInput true "expectedVersion为字符串；qualified到proposal/lost，proposal到negotiation/lost，negotiation到won/lost；终态不可重开"
// @Success 200 {object} response.Response
// @Failure 400,401,403,404,409,500 {object} response.Response
// @Router /dealflow/customers/{id}/opportunities/{opportunityId}/transition [post]
func (api DepartmentAPI) TransitionOpportunity(c *gin.Context) {
	req, id, ok := departmentRequest(c)
	if !ok {
		return
	}
	opportunityID, ok := opportunityPathID(c)
	if !ok {
		return
	}
	var input service.OpportunityTransitionInput
	if !strictBody(c, &input, 16384) {
		return
	}
	crmResult(c, nil, req.service.TransitionOpportunity(c.Request.Context(), req.scope, id, opportunityID, input))
}

// OpportunityHistory returns the bounded forward-only stage history.
// @Tags DealFlow CRM
// @Summary 查询商机阶段历史（创建及所有转换，按版本升序）
// @Security ApiKeyAuth
// @Produce json
// @Param X-Tenant-ID header string true "当前租户 ID"
// @Param id path string true "客户 ID"
// @Param opportunityId path string true "商机 ID"
// @Success 200 {object} response.Response{data=[]tenant.OpportunityHistoryView}
// @Failure 400,401,403,404,500 {object} response.Response
// @Router /dealflow/customers/{id}/opportunities/{opportunityId}/history [get]
func (api DepartmentAPI) OpportunityHistory(c *gin.Context) {
	req, id, ok := departmentRequest(c)
	if !ok {
		return
	}
	opportunityID, ok := opportunityPathID(c)
	if !ok {
		return
	}
	result, err := req.service.OpportunityHistory(c.Request.Context(), req.scope, id, opportunityID)
	crmResult(c, result, err)
}
func opportunityPathID(c *gin.Context) (uint64, bool) {
	raw := c.Param("opportunityId")
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 || strconv.FormatUint(id, 10) != raw {
		failService(c, service.ErrCRMInput)
		return 0, false
	}
	return id, true
}
