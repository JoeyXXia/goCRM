package tenant

import (
	"context"
	"errors"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/tenant"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrOpportunityNotFound      = errors.New("opportunity not found")
	ErrOpportunityConflict      = errors.New("invalid opportunity transition or stale version")
	ErrCustomerHasOpportunities = errors.New("customer has opportunities")
)

const MaxOpportunityCents int64 = 999999999999

type OpportunityInput struct {
	Name              string `json:"name" binding:"required" maxLength:"128"`
	AmountCents       string `json:"amountCents" binding:"required" example:"12345"`
	ExpectedCloseDate string `json:"expectedCloseDate" binding:"required" example:"2026-12-31"`
}
type OpportunityTransitionInput struct {
	Stage           string `json:"stage" binding:"required"`
	Reason          string `json:"reason" maxLength:"512"`
	ExpectedVersion uint64 `json:"expectedVersion,string" swaggertype:"string" binding:"required"`
}
type OpportunityView struct {
	model.Opportunity
	ExpectedCloseDate string   `json:"expectedCloseDate"`
	Currency          string   `json:"currency"`
	AvailableStages   []string `json:"availableStages"`
}
type OpportunitySearch struct {
	Page, PageSize int
	Stage, Keyword string
}
type OpportunityPage struct {
	List     []OpportunityView `json:"list"`
	Total    int64             `json:"total"`
	Page     int               `json:"page"`
	PageSize int               `json:"pageSize"`
}
type OpportunityHistoryView struct {
	model.OpportunityHistory
	ActorName string `json:"actorName"`
}

func opportunityStages(stage string) []string {
	switch stage {
	case "qualified":
		return []string{"proposal", "lost"}
	case "proposal":
		return []string{"negotiation", "lost"}
	case "negotiation":
		return []string{"won", "lost"}
	default:
		return []string{}
	}
}
func validOpportunityStage(stage string) bool {
	switch stage {
	case "qualified", "proposal", "negotiation", "won", "lost":
		return true
	}
	return false
}
func opportunityView(row model.Opportunity, write bool) OpportunityView {
	stages := []string{}
	if write {
		stages = opportunityStages(row.Stage)
	}
	return OpportunityView{Opportunity: row, ExpectedCloseDate: row.ExpectedCloseDate.Format("2006-01-02"), Currency: "CNY", AvailableStages: stages}
}
func cleanOpportunity(input OpportunityInput) (OpportunityInput, int64, time.Time, error) {
	input.Name = strings.TrimSpace(input.Name)
	amount, err := strconv.ParseInt(input.AmountCents, 10, 64)
	if err != nil || amount < 1 || amount > MaxOpportunityCents || strconv.FormatInt(amount, 10) != input.AmountCents || input.Name == "" || utf8.RuneCountInString(input.Name) > 128 {
		return input, 0, time.Time{}, ErrCRMInput
	}
	date, err := time.Parse("2006-01-02", input.ExpectedCloseDate)
	if err != nil || date.Year() < 1000 || date.Year() > 9999 || date.Format("2006-01-02") != input.ExpectedCloseDate {
		return input, 0, time.Time{}, ErrCRMInput
	}
	return input, amount, date, nil
}
func (s *Service) opportunityFind(ctx context.Context, parent model.Customer, id uint64, lock bool) (model.Opportunity, error) {
	var row model.Opportunity
	q := s.db.WithContext(ctx).Where("tenant_id = ? AND customer_id = ? AND id = ?", parent.TenantID, parent.ID, id)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = ErrOpportunityNotFound
	}
	return row, err
}
func (s *Service) CreateOpportunity(ctx context.Context, scope TenantContext, customerID uint64, input OpportunityInput) (OpportunityView, error) {
	input, amount, date, err := cleanOpportunity(input)
	if err != nil {
		return OpportunityView{}, err
	}
	var saved model.Opportunity
	err = s.customerWrite(ctx, scope, func(svc *Service, current TenantContext) error {
		parent, err := svc.customerFind(ctx, current, customerID, "update", true)
		if err != nil {
			return err
		}
		saved = model.Opportunity{TenantID: parent.TenantID, CustomerID: parent.ID, Name: input.Name, AmountCents: amount, ExpectedCloseDate: date, Stage: "qualified", Version: 1, CreatedAt: time.Now().UTC().Truncate(time.Millisecond)}
		if err := svc.db.Create(&saved).Error; err != nil {
			return err
		}
		if err := svc.db.Create(&model.OpportunityHistory{TenantID: parent.TenantID, OpportunityID: saved.ID, Version: 1, ActorID: current.membership.UserID, ToStage: saved.Stage, CreatedAt: saved.CreatedAt}).Error; err != nil {
			return err
		}
		return svc.writeAudit(ctx, current, model.AuditEvent{CustomerID: parent.ID, SubjectID: saved.ID, Action: "opportunity.create"})
	})
	if err != nil {
		return OpportunityView{}, err
	}
	return opportunityView(saved, true), nil
}
func (s *Service) Opportunities(ctx context.Context, scope TenantContext, customerID uint64, input OpportunitySearch) (OpportunityPage, error) {
	result := OpportunityPage{List: []OpportunityView{}, Page: input.Page, PageSize: input.PageSize}
	if input.Page < 1 || input.Page > 1000000 || input.PageSize < 1 || input.PageSize > 100 || (input.Stage != "" && !validOpportunityStage(input.Stage)) || utf8.RuneCountInString(input.Keyword) > 128 {
		return result, ErrCRMInput
	}
	if s.db == nil {
		return result, ErrUnavailable
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		svc := New(tx)
		parent, err := svc.customerFind(ctx, scope, customerID, "read", false)
		if err != nil {
			return err
		}
		write, err := svc.canUpdateCustomer(ctx, scope, parent.ID)
		if err != nil {
			return err
		}
		q := tx.Model(&model.Opportunity{}).Where("tenant_id = ? AND customer_id = ?", parent.TenantID, parent.ID)
		if input.Stage != "" {
			q = q.Where("stage = ?", input.Stage)
		}
		if input.Keyword != "" {
			q = q.Where("LOCATE(?,name)>0", input.Keyword)
		}
		if err := q.Session(&gorm.Session{}).Count(&result.Total).Error; err != nil {
			return err
		}
		var rows []model.Opportunity
		if err := q.Order("id DESC").Offset((input.Page - 1) * input.PageSize).Limit(input.PageSize).Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			result.List = append(result.List, opportunityView(row, write))
		}
		return nil
	})
	return result, err
}
func (s *Service) TransitionOpportunity(ctx context.Context, scope TenantContext, customerID, id uint64, input OpportunityTransitionInput) error {
	input.Reason = strings.TrimSpace(input.Reason)
	if !validOpportunityStage(input.Stage) || input.ExpectedVersion == 0 || utf8.RuneCountInString(input.Reason) > 512 || ((input.Stage == "won" || input.Stage == "lost") && input.Reason == "") {
		return ErrCRMInput
	}
	return s.customerWrite(ctx, scope, func(svc *Service, current TenantContext) error {
		parent, err := svc.customerFind(ctx, current, customerID, "update", true)
		if err != nil {
			return err
		}
		row, err := svc.opportunityFind(ctx, parent, id, true)
		if err != nil {
			return err
		}
		allowed := false
		for _, target := range opportunityStages(row.Stage) {
			if target == input.Stage {
				allowed = true
			}
		}
		if row.Version != input.ExpectedVersion || !allowed {
			return ErrOpportunityConflict
		}
		next := row.Version + 1
		now := time.Now().UTC().Truncate(time.Millisecond)
		if err := svc.db.Model(&model.Opportunity{}).Where("tenant_id = ? AND id = ?", parent.TenantID, row.ID).Updates(map[string]any{"stage": input.Stage, "reason": input.Reason, "version": next}).Error; err != nil {
			return err
		}
		if err := svc.db.Create(&model.OpportunityHistory{TenantID: parent.TenantID, OpportunityID: row.ID, Version: next, ActorID: current.membership.UserID, FromStage: row.Stage, ToStage: input.Stage, Reason: input.Reason, CreatedAt: now}).Error; err != nil {
			return err
		}
		return svc.writeAudit(ctx, current, model.AuditEvent{CustomerID: parent.ID, SubjectID: row.ID, Action: "opportunity.transition"})
	})
}
func (s *Service) OpportunityHistory(ctx context.Context, scope TenantContext, customerID, id uint64) ([]OpportunityHistoryView, error) {
	rows := []OpportunityHistoryView{}
	parent, err := s.customerFind(ctx, scope, customerID, "read", false)
	if err != nil {
		return rows, err
	}
	if _, err := s.opportunityFind(ctx, parent, id, false); err != nil {
		return rows, err
	}
	err = s.db.WithContext(ctx).Model(&model.OpportunityHistory{}).Select("crm_opportunity_history.*, COALESCE(NULLIF(sys_users.nick_name,''),sys_users.username,'已移除成员') AS actor_name").Joins("LEFT JOIN sys_users ON sys_users.id=crm_opportunity_history.actor_id").Where("tenant_id = ? AND opportunity_id = ?", parent.TenantID, id).Order("version ASC").Find(&rows).Error
	return rows, err
}
