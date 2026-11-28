CREATE TABLE IF NOT EXISTS crm_opportunities (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    tenant_id BIGINT UNSIGNED NOT NULL,
    customer_id BIGINT UNSIGNED NOT NULL,
    name VARCHAR(128) NOT NULL,
    amount_cents BIGINT NOT NULL,
    expected_close_date DATE NOT NULL,
    stage VARCHAR(16) NOT NULL,
    reason VARCHAR(512) NOT NULL,
    version BIGINT UNSIGNED NOT NULL,
    created_at DATETIME(3) NOT NULL,
    UNIQUE KEY uq_opportunities_tenant_id (tenant_id,id),
    KEY idx_opportunities_customer_stage (tenant_id,customer_id,stage,id),
    CONSTRAINT fk_opportunities_customer FOREIGN KEY (tenant_id,customer_id) REFERENCES crm_customers(tenant_id,id),
    CONSTRAINT ck_opportunities_amount CHECK (amount_cents BETWEEN 1 AND 999999999999),
    CONSTRAINT ck_opportunities_stage CHECK (stage IN ('qualified','proposal','negotiation','won','lost')),
    CONSTRAINT ck_opportunities_version CHECK (version >= 1)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS crm_opportunity_history (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    tenant_id BIGINT UNSIGNED NOT NULL,
    opportunity_id BIGINT UNSIGNED NOT NULL,
    version BIGINT UNSIGNED NOT NULL,
    actor_id BIGINT UNSIGNED NOT NULL,
    from_stage VARCHAR(16) NOT NULL,
    to_stage VARCHAR(16) NOT NULL,
    reason VARCHAR(512) NOT NULL,
    created_at DATETIME(3) NOT NULL,
    UNIQUE KEY uq_opportunity_history_version (tenant_id,opportunity_id,version),
    CONSTRAINT fk_opportunity_history_parent FOREIGN KEY (tenant_id,opportunity_id) REFERENCES crm_opportunities(tenant_id,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
