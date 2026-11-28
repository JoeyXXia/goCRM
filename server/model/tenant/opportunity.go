package tenant

import "time"

// Customer is the access root; owner and department are never copied here.
type Opportunity struct {
	ID                uint64    `json:"id,string" swaggertype:"string"`
	TenantID          uint64    `json:"tenantId,string" swaggertype:"string"`
	CustomerID        uint64    `json:"customerId,string" swaggertype:"string"`
	Name              string    `json:"name"`
	AmountCents       int64     `json:"amountCents,string" swaggertype:"string"`
	ExpectedCloseDate time.Time `json:"-" swaggerignore:"true"`
	Stage             string    `json:"stage"`
	Reason            string    `json:"reason"`
	Version           uint64    `json:"version,string" swaggertype:"string"`
	CreatedAt         time.Time `json:"createdAt"`
}

func (Opportunity) TableName() string { return "crm_opportunities" }

type OpportunityHistory struct {
	ID            uint64    `json:"id,string" swaggertype:"string"`
	TenantID      uint64    `json:"tenantId,string" swaggertype:"string"`
	OpportunityID uint64    `json:"opportunityId,string" swaggertype:"string"`
	Version       uint64    `json:"version,string" swaggertype:"string"`
	ActorID       uint64    `json:"actorId,string" swaggertype:"string"`
	FromStage     string    `json:"fromStage"`
	ToStage       string    `json:"toStage"`
	Reason        string    `json:"reason"`
	CreatedAt     time.Time `json:"createdAt"`
}

func (OpportunityHistory) TableName() string { return "crm_opportunity_history" }
