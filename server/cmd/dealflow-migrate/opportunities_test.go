package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/flipped-aurora/gin-vue-admin/server/internal/testmysql"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/tenant"
	"github.com/flipped-aurora/gin-vue-admin/server/service/tenant"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/google/uuid"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
	"os"
	"sync"
	"testing"
	"time"
)

func verifyOpportunities(t *testing.T, f activityFixture) {
	svc := tenant.New(f.db)
	admin, err := svc.ResolveTenant(f.ctx, uint64(f.admin.ID), f.enterprise.ID)
	requireOK(t, err)
	newMember := func(role string) (system.SysUser, string) {
		u := system.SysUser{Username: "d12-" + uuid.NewString(), UUID: uuid.New(), Password: "!", Enable: 1, NickName: "商机" + role}
		requireOK(t, f.db.Omit(clause.Associations).Create(&u).Error)
		_, err := svc.SaveMember(f.ctx, admin, 0, tenant.MemberInput{UserID: uint64(u.ID), DepartmentID: f.department.ID, RoleKey: role, Status: "active"})
		requireOK(t, err)
		jwt := utils.NewJWT()
		token, err := jwt.CreateToken(jwt.CreateClaims(request.BaseClaims{ID: u.ID, UUID: u.UUID, AuthorityId: 704}))
		requireOK(t, err)
		return u, token
	}
	_, sales := newMember("sales")
	target, newToken := newMember("sales")
	_, finance := newMember("finance")
	call := func(method, path, token, body string, status int) json.RawMessage {
		return f.call(t, method, path, token, body, status, f.enterprise.ID)
	}
	var customer, other model.Customer
	requireOK(t, json.Unmarshal(call("POST", "/api/dealflow/customers", sales, `{"name":"商机父客户"}`, 200), &customer))
	requireOK(t, json.Unmarshal(call("POST", "/api/dealflow/customers", sales, `{"name":"另一客户"}`, 200), &other))
	base := fmt.Sprintf("/api/dealflow/customers/%d/opportunities", customer.ID)
	body := `{"name":"设备采购","amountCents":"12345","expectedCloseDate":"2027-01-31"}`
	var op tenant.OpportunityView
	requireOK(t, json.Unmarshal(call("POST", base, sales, body, 200), &op))
	if op.AmountCents != 12345 || op.Stage != "qualified" || op.Version != 1 || op.TenantID != f.enterprise.ID || op.CustomerID != customer.ID || op.ExpectedCloseDate != "2027-01-31" || op.Currency != "CNY" {
		t.Fatal("wrong opportunity defaults or precision")
	}
	var wire map[string]any
	requireOK(t, json.Unmarshal(call("POST", base, sales, `{"name":"最大金额","amountCents":"999999999999","expectedCloseDate":"2028-02-29"}`, 200), &wire))
	if wire["amountCents"] != "999999999999" || wire["version"] != "1" {
		t.Fatal("money/version must be strings")
	}
	for _, amount := range []string{"0", "-1", "01", "+1", "1.01", "1e2", "1000000000000", "9223372036854775808"} {
		call("POST", base, sales, fmt.Sprintf(`{"name":"bad","amountCents":"%s","expectedCloseDate":"2027-01-31"}`, amount), 400)
	}
	for _, bad := range []string{
		`{"name":"bad","amountCents":100,"expectedCloseDate":"2027-01-31"}`,
		`{"name":"bad","amountCents":"1","expectedCloseDate":"2027-02-29"}`,
		`{"name":"bad","amountCents":"1","expectedCloseDate":"2027-01-01T00:00:00Z"}`,
		`{"name":"bad","amountCents":"1","expectedCloseDate":"0999-01-01"}`,
		`{"name":"bad","amountCents":"1","expectedCloseDate":"2027-01-31","ownerId":"1"}`,
		`{"name":"bad","amountCents":"1","expectedCloseDate":"2027-01-31","stage":"won"}`,
	} {
		call("POST", base, sales, bad, 400)
	}
	call("POST", base, finance, body, 403)
	var page tenant.OpportunityPage
	requireOK(t, json.Unmarshal(call("GET", base+"?stage=qualified&keyword=设备&page=1&pageSize=1", sales, "", 200), &page))
	if page.Total != 1 || len(page.List) != 1 || page.List[0].ID != op.ID {
		t.Fatal("filters or count wrong")
	}
	requireOK(t, json.Unmarshal(call("GET", base+"?stage=qualified&page=2&pageSize=1", sales, "", 200), &page))
	if page.Total != 2 || len(page.List) != 1 {
		t.Fatal("pagination wrong")
	}
	requireOK(t, json.Unmarshal(call("GET", base, finance, "", 200), &page))
	if len(page.List[0].AvailableStages) != 0 {
		t.Fatal("read-only stages exposed")
	}
	for _, query := range []string{"stage=bad", "page=0", "pageSize=101", "stage=won&stage=lost", "scope=ALL"} {
		call("GET", base+"?"+query, sales, "", 400)
	}
	history := fmt.Sprintf("%s/%d/history", base, op.ID)
	transition := fmt.Sprintf("%s/%d/transition", base, op.ID)
	call("GET", fmt.Sprintf("/api/dealflow/customers/%d/opportunities/%d/history", other.ID, op.ID), sales, "", 404)
	foreignScope, err := svc.ResolveTenant(f.ctx, uint64(f.oldOwner.ID), f.foreign.ID)
	requireOK(t, err)
	foreign, err := svc.CreateCustomer(f.ctx, foreignScope, tenant.CustomerInput{Name: "异企业商机客户"})
	requireOK(t, err)
	foreignURL := fmt.Sprintf("/api/dealflow/customers/%d/opportunities", foreign.ID)
	call("GET", foreignURL, sales, "", 404)
	call("POST", foreignURL, sales, body, 404)
	f.call(t, "GET", history, f.oldToken, "", 404, f.foreign.ID)
	call("POST", transition, finance, `{"stage":"proposal","expectedVersion":"1"}`, 403)
	call("POST", transition, sales, `{"stage":"won","reason":"跳过","expectedVersion":"1"}`, 409)
	call("POST", transition, sales, `{"stage":"proposal","expectedVersion":"2"}`, 409)
	call("POST", transition, sales, `{"stage":"proposal","expectedVersion":1}`, 400)
	call("POST", transition, sales, `{"stage":"lost","expectedVersion":"1"}`, 400)
	// A history or audit insert failure must roll back the earlier state update.
	for _, table := range []string{"crm_opportunity_history", "crm_audit_events"} {
		func() {
			hook := "test:reject_day12"
			requireOK(t, f.db.Callback().Create().Before("gorm:create").Register(hook, func(tx *gorm.DB) {
				if tx.Statement.Table == table {
					tx.AddError(errors.New("injected opportunity failure"))
				}
			}))
			defer func() { requireOK(t, f.db.Callback().Create().Remove(hook)) }()
			call("POST", transition, sales, `{"stage":"proposal","expectedVersion":"1"}`, 500)
			call("POST", base, sales, body, 500)
		}()
		var stored model.Opportunity
		requireOK(t, f.db.Take(&stored, op.ID).Error)
		if stored.Stage != "qualified" || stored.Version != 1 {
			t.Fatal("failed insert left stage changes")
		}
		var count int64
		requireOK(t, f.db.Model(&model.Opportunity{}).Where("customer_id = ?", customer.ID).Count(&count).Error)
		if count != 2 {
			t.Fatal("failed create survived rollback")
		}
	}
	call("POST", transition, sales, `{"stage":"proposal","expectedVersion":"1"}`, 200)
	call("POST", transition, sales, `{"stage":"negotiation","expectedVersion":"1"}`, 409)
	call("POST", transition, sales, `{"stage":"negotiation","expectedVersion":"2"}`, 200)
	call("POST", transition, sales, `{"stage":"won","reason":"方案确认","expectedVersion":"3"}`, 200)
	call("POST", transition, sales, `{"stage":"lost","reason":"不可重开","expectedVersion":"4"}`, 409)
	var events []tenant.OpportunityHistoryView
	requireOK(t, json.Unmarshal(call("GET", history, sales, "", 200), &events))
	if len(events) != 4 || events[0].FromStage != "" || events[3].ToStage != "won" || events[3].Reason != "方案确认" || events[3].Version != 4 {
		t.Fatal("stage history incorrect")
	}
	requireOK(t, json.Unmarshal(call("GET", base+"?stage=won", sales, "", 200), &page))
	if page.Total != 1 || len(page.List) != 1 || len(page.List[0].AvailableStages) != 0 {
		t.Fatal("terminal filter or actions wrong")
	}
	otherID := wire["id"].(string)
	call("POST", base+"/"+otherID+"/transition", sales, `{"stage":"lost","reason":"预算取消","expectedVersion":"1"}`, 200)
	call("DELETE", fmt.Sprintf("/api/dealflow/customers/%d", customer.ID), f.adminToken, "", 409)
	// Customer transfer changes all child access without copying ownership.
	call("POST", fmt.Sprintf("/api/dealflow/customers/%d/transfer", customer.ID), f.adminToken, fmt.Sprintf(`{"ownerId":"%d"}`, target.ID), 200)
	call("GET", base, sales, "", 404)
	call("GET", history, sales, "", 404)
	call("POST", transition, sales, `{"stage":"lost","reason":"old","expectedVersion":"4"}`, 404)
	requireOK(t, json.Unmarshal(call("GET", base, newToken, "", 200), &page))
	if page.Total != 2 {
		t.Fatal("new owner lost opportunities")
	}
	call("GET", history, newToken, "", 200)
	// SQL constraints independently reject invalid money and cross-tenant links.
	invalid := model.Opportunity{TenantID: f.enterprise.ID, CustomerID: customer.ID, Name: "bad", AmountCents: 0, ExpectedCloseDate: time.Now(), Stage: "qualified", Version: 1, CreatedAt: time.Now()}
	if err := f.db.Create(&invalid).Error; err == nil {
		t.Fatal("database allowed zero amount")
	}
	invalid.ID = 0
	invalid.AmountCents = 1
	invalid.CustomerID = foreign.ID
	if err := f.db.Create(&invalid).Error; err == nil {
		t.Fatal("database allowed foreign customer")
	}
	invalid.ID = 0
	invalid.CustomerID = customer.ID
	invalid.Stage = "arbitrary"
	if err := f.db.Create(&invalid).Error; err == nil {
		t.Fatal("database allowed invalid stage")
	}
	invalid.ID = 0
	invalid.Stage = "qualified"
	invalid.Version = 0
	if err := f.db.Create(&invalid).Error; err == nil {
		t.Fatal("database allowed zero version")
	}
}

func TestDay12ConcurrentTransitions(t *testing.T) {
	if os.Getenv("DEALFLOW_TEST_DSN") == "" {
		t.Skip("DEALFLOW_TEST_DSN is not set")
	}
	cfg, err := testmysql.Config(os.Getenv("DEALFLOW_TEST_DSN"))
	requireOK(t, err)
	cfg.ParseTime = true
	pool, err := sql.Open("mysql", cfg.FormatDSN())
	requireOK(t, err)
	t.Cleanup(func() { pool.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: pool}), &gorm.Config{IgnoreRelationshipsWhenMigrating: true, Logger: logger.Default.LogMode(logger.Silent)})
	requireOK(t, err)
	if !db.Migrator().HasTable(&system.SysUser{}) {
		requireOK(t, db.Migrator().CreateTable(&system.SysUser{}))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	requireOK(t, migrate(ctx, pool, true))
	user := system.SysUser{Username: "d12-race-" + uuid.NewString(), UUID: uuid.New(), Password: "!", Enable: 1}
	requireOK(t, db.Omit(clause.Associations).Create(&user).Error)
	t.Cleanup(func() { requireOK(t, db.Unscoped().Delete(&user).Error) })
	svc := tenant.New(db)
	enterprise, err := svc.Provision(ctx, tenant.ProvisionInput{Code: "d12-" + uuid.NewString(), Name: "Day12 race", AdminUserID: uint64(user.ID)})
	requireOK(t, err)
	t.Cleanup(func() {
		for _, m := range []any{&model.OpportunityHistory{}, &model.Opportunity{}, &model.AuditEvent{}, &model.Customer{}, &model.Membership{}, &model.Department{}} {
			requireOK(t, db.Where("tenant_id = ?", enterprise.ID).Delete(m).Error)
		}
		requireOK(t, db.Delete(&enterprise).Error)
	})
	scope, err := svc.ResolveTenant(ctx, uint64(user.ID), enterprise.ID)
	requireOK(t, err)
	customer, err := svc.CreateCustomer(ctx, scope, tenant.CustomerInput{Name: "race"})
	requireOK(t, err)
	op, err := svc.CreateOpportunity(ctx, scope, customer.ID, tenant.OpportunityInput{Name: "race", AmountCents: "1", ExpectedCloseDate: "2027-01-31"})
	requireOK(t, err)
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, stage := range []string{"proposal", "lost"} {
		wg.Add(1)
		go func(stage string) {
			defer wg.Done()
			<-start
			results <- svc.TransitionOpportunity(ctx, scope, customer.ID, op.ID, tenant.OpportunityTransitionInput{Stage: stage, Reason: "race", ExpectedVersion: 1})
		}(stage)
	}
	close(start)
	wg.Wait()
	close(results)
	success, conflict := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if errors.Is(err, tenant.ErrOpportunityConflict) {
			conflict++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatalf("concurrent results: success=%d conflict=%d", success, conflict)
	}
	history, err := svc.OpportunityHistory(ctx, scope, customer.ID, op.ID)
	requireOK(t, err)
	if len(history) != 2 || history[1].Version != 2 {
		t.Fatal("concurrent history not atomic")
	}
}
