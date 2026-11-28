package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"errors"
	"github.com/flipped-aurora/gin-vue-admin/server/internal/testmysql"
	"strings"
)

//go:embed 007_opportunities.sql
var opportunitiesSQL string

func migrateOpportunities(ctx context.Context, conn *sql.Conn) error {
	checksum := sha256.Sum256([]byte(opportunitiesSQL))
	var recorded []byte
	err := conn.QueryRowContext(ctx, "SELECT checksum FROM crm_schema_migrations WHERE version=7").Scan(&recorded)
	pending := errors.Is(err, sql.ErrNoRows)
	if err != nil && !pending {
		return err
	}
	if !pending && !bytes.Equal(recorded, checksum[:]) {
		return errors.New("migration 007 checksum mismatch")
	}
	if pending {
		for _, statement := range strings.Split(opportunitiesSQL, ";") {
			if strings.TrimSpace(statement) != "" {
				if _, err := conn.ExecContext(ctx, statement); err != nil {
					return err
				}
			}
		}
	}
	err = verifySignatures(ctx, conn, `SELECT TABLE_NAME,GROUP_CONCAT(CONCAT(COLUMN_NAME,':',COLUMN_TYPE,':',IS_NULLABLE,':',EXTRA) ORDER BY ORDINAL_POSITION)
 FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME IN ('crm_opportunities','crm_opportunity_history') GROUP BY TABLE_NAME`, map[string]string{
		"crm_opportunities":       "id:bigint unsigned:NO:auto_increment,tenant_id:bigint unsigned:NO:,customer_id:bigint unsigned:NO:,name:varchar(128):NO:,amount_cents:bigint:NO:,expected_close_date:date:NO:,stage:varchar(16):NO:,reason:varchar(512):NO:,version:bigint unsigned:NO:,created_at:datetime(3):NO:",
		"crm_opportunity_history": "id:bigint unsigned:NO:auto_increment,tenant_id:bigint unsigned:NO:,opportunity_id:bigint unsigned:NO:,version:bigint unsigned:NO:,actor_id:bigint unsigned:NO:,from_stage:varchar(16):NO:,to_stage:varchar(16):NO:,reason:varchar(512):NO:,created_at:datetime(3):NO:",
	})
	if err != nil {
		return err
	}
	prefix := testmysql.Database + "."
	err = verifySignatures(ctx, conn, `SELECT CONCAT(TABLE_NAME,'.',CONSTRAINT_NAME),GROUP_CONCAT(CONCAT(COLUMN_NAME,IF(REFERENCED_TABLE_NAME IS NULL,'',CONCAT('->',REFERENCED_TABLE_SCHEMA,'.',REFERENCED_TABLE_NAME,'.',REFERENCED_COLUMN_NAME))) ORDER BY ORDINAL_POSITION)
 FROM information_schema.KEY_COLUMN_USAGE WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME IN ('crm_opportunities','crm_opportunity_history') GROUP BY TABLE_NAME,CONSTRAINT_NAME`, map[string]string{
		"crm_opportunities.PRIMARY":                              "id",
		"crm_opportunities.uq_opportunities_tenant_id":           "tenant_id,id",
		"crm_opportunities.fk_opportunities_customer":            "tenant_id->" + prefix + "crm_customers.tenant_id,customer_id->" + prefix + "crm_customers.id",
		"crm_opportunity_history.PRIMARY":                        "id",
		"crm_opportunity_history.uq_opportunity_history_version": "tenant_id,opportunity_id,version",
		"crm_opportunity_history.fk_opportunity_history_parent":  "tenant_id->" + prefix + "crm_opportunities.tenant_id,opportunity_id->" + prefix + "crm_opportunities.id",
	})
	if err != nil {
		return err
	}
	err = verifySignatures(ctx, conn, `SELECT CONCAT(TABLE_NAME,'.',INDEX_NAME),GROUP_CONCAT(COLUMN_NAME ORDER BY SEQ_IN_INDEX) FROM information_schema.STATISTICS WHERE TABLE_SCHEMA=DATABASE() AND INDEX_NAME='idx_opportunities_customer_stage' GROUP BY TABLE_NAME,INDEX_NAME`, map[string]string{"crm_opportunities.idx_opportunities_customer_stage": "tenant_id,customer_id,stage,id"})
	if err != nil {
		return err
	}
	err = verifySignatures(ctx, conn, `SELECT CONSTRAINT_NAME,CONCAT(CONSTRAINT_TYPE,':',ENFORCED) FROM information_schema.TABLE_CONSTRAINTS WHERE CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME='crm_opportunities' AND CONSTRAINT_TYPE='CHECK'`, map[string]string{
		"ck_opportunities_amount": "CHECK:YES", "ck_opportunities_stage": "CHECK:YES", "ck_opportunities_version": "CHECK:YES",
	})
	if err != nil {
		return err
	}
	if pending {
		_, err = conn.ExecContext(ctx, "INSERT INTO crm_schema_migrations VALUES (7, ?)", checksum[:])
	}
	return err
}
