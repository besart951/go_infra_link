// Package transfer moves one reviewed company archive without contacting a
// payment provider or restoring credentials and transient session authority.
package transfer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrScope = errors.New("archive scope mismatch")
var ErrChanged = errors.New("company or archive differs from its reviewed checkpoint")
var ErrActive = errors.New("company has unfinished jobs")

type Bundle struct {
	Version int                          `json:"version"`
	Tenant  string                       `json:"tenant"`
	Tables  map[string][]json.RawMessage `json:"tables"`
	Digest  string                       `json:"digest"`
}
type table struct {
	name, scope string
	omit        []string
}

const own = "tenant_id=$1"
const orderScope = "order_id IN (SELECT id FROM billing_orders WHERE tenant_id=$1)"
const participants = `id IN (SELECT person_id FROM memberships WHERE tenant_id=$1 UNION SELECT actor_id FROM editor_changes WHERE tenant_id=$1 UNION SELECT actor_id FROM planning_history WHERE tenant_id=$1 UNION SELECT actor_id FROM project_jobs WHERE tenant_id=$1 UNION SELECT actor_id FROM planning_commands WHERE tenant_id=$1 UNION SELECT actor_id FROM catalog_history WHERE tenant_id=$1 UNION SELECT actor_id FROM catalog_commands WHERE tenant_id=$1 UNION SELECT actor_id FROM company_template_versions WHERE tenant_id=$1 UNION SELECT claimed_by FROM customer_starts WHERE tenant_id=$1 UNION SELECT person_id FROM edit_seats WHERE tenant_id=$1 UNION SELECT actor_id FROM organization_audit WHERE tenant_id=$1 UNION SELECT actor_id FROM editor_batch_receipts WHERE tenant_id=$1 UNION SELECT person_id FROM notifications WHERE tenant_id=$1)`

var tables = []table{
	{"tenants", "id=$1", []string{"migration_frozen"}}, {"identities", participants, []string{"email"}}, {"projects", own, nil}, {"memberships", own, nil}, {"project_members", own, nil}, {"phase_grants", own, nil},
	{"org_teams", own, nil}, {"org_team_members", own, nil}, {"org_phases", own, nil}, {"org_roles", own, nil}, {"org_role_rights", own, nil}, {"project_role_scopes", own, nil}, {"project_role_assignments", own, nil}, {"organization_audit", own, nil},
	{"project_streams", own, nil}, {"editor_rows", own, []string{"parent_kind", "bacnet_type", "bacnet_number"}}, {"editor_changes", own, nil}, {"editor_batch_receipts", own, nil}, {"customer_starts", own, nil},
	{"billing_orders", own, []string{"buyer_hash"}}, {"company_subscriptions", own, nil}, {"edit_seats", own, nil}, {"billing_invoices", orderScope, nil}, {"billing_events", orderScope, nil},
	{"fixture_subscriptions", orderScope, nil}, {"fixture_invoices", orderScope, nil}, {"fixture_commands", orderScope, nil},
	{"planning_catalog", own, nil}, {"catalog_history", own, nil}, {"catalog_commands", own, nil}, {"facility_nodes", own, nil}, {"facility_links", own, nil}, {"device_assignments", own, nil}, {"device_project_overrides", own, nil}, {"editor_invalidations", own, nil}, {"planning_history", own, nil},
	{"company_templates", own, nil}, {"company_template_versions", own, nil}, {"project_templates", own, nil}, {"template_versions", own, nil}, {"template_origins", own, nil}, {"planning_commands", own, nil}, {"project_jobs", own, []string{"session_hash"}},
	{"job_notifications", "job_id IN (SELECT id FROM project_jobs WHERE tenant_id=$1)", nil}, {"copied_devices", own, nil}, {"notifications", own, nil},
}

func checksum(b Bundle) (string, error) {
	b.Digest = ""
	payload, err := json.Marshal(b)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}

// canonicalRecord sorts object keys at every level without converting database
// integers to floating point. Arrays retain their application-defined order.
func canonicalRecord(raw json.RawMessage) (json.RawMessage, error) {
	if !json.Valid(raw) {
		return nil, ErrScope
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var row map[string]any
	if err := decoder.Decode(&row); err != nil || row == nil {
		return nil, ErrScope
	}
	return json.Marshal(row)
}

func exportTx(ctx context.Context, tx pgx.Tx, tenant string) (Bundle, error) {
	b := Bundle{Version: archiveVersion, Tenant: tenant, Tables: map[string][]json.RawMessage{}}
	if _, err := tx.Exec(ctx, "SET LOCAL TIME ZONE 'UTC'"); err != nil {
		return b, err
	}
	for _, t := range tables {
		expr := "to_jsonb(r)"
		for _, key := range t.omit {
			expr += " - '" + key + "'"
		}
		rows, err := tx.Query(ctx, "SELECT ("+expr+")::text FROM "+t.name+" r WHERE "+t.scope, tenant)
		if err != nil {
			return b, err
		}
		var values []json.RawMessage
		for rows.Next() {
			var v string
			if err = rows.Scan(&v); err != nil {
				rows.Close()
				return b, err
			}
			canonical, err := canonicalRecord([]byte(v))
			if err != nil {
				rows.Close()
				return b, err
			}
			values = append(values, canonical)
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return b, err
		}
		if values == nil {
			values = []json.RawMessage{}
		}
		slices.SortFunc(values, func(a, b json.RawMessage) int { return bytes.Compare(a, b) })
		b.Tables[t.name] = values
	}
	if len(b.Tables["tenants"]) != 1 {
		return b, ErrScope
	}
	var err error
	b.Digest, err = checksum(b)
	return b, err
}
func Export(ctx context.Context, pool *pgxpool.Pool, tenant string) (Bundle, error) {
	var b Bundle
	err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error { var err error; b, err = exportTx(ctx, tx, tenant); return err })
	return b, err
}
func Freeze(ctx context.Context, pool *pgxpool.Pool, tenant string, frozen bool) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "UPDATE tenants SET migration_frozen=$2 WHERE id::text=$1", tenant, frozen)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrScope
		}
		var active bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM project_jobs WHERE tenant_id=$1 AND status IN ('queued','running')) OR EXISTS(SELECT 1 FROM fixture_commands c JOIN billing_orders o ON o.id=c.order_id LEFT JOIN billing_events e ON e.id=c.notice->>'ID' WHERE o.tenant_id=$1 AND e.id IS NULL)", tenant).Scan(&active); err != nil {
			return err
		}
		if active && frozen {
			return ErrActive
		}
		return nil
	})
}
func (b Bundle) Validate(tenant string) error {
	expected := tablesForVersion(b.Version)
	if b.Tenant != tenant || tenant == "" || b.Version < 1 || b.Version > archiveVersion || len(b.Tables) != len(expected) || len(b.Tables["tenants"]) != 1 {
		return ErrScope
	}
	digest, err := checksum(b)
	if err != nil || digest != b.Digest {
		return ErrChanged
	}
	for _, t := range expected {
		list, ok := b.Tables[t.name]
		if !ok || list == nil {
			return ErrScope
		}
		for _, raw := range list {
			var v map[string]json.RawMessage
			if json.Unmarshal(raw, &v) != nil {
				return ErrScope
			}
			var id string
			key := "tenant_id"
			if t.name == "tenants" {
				key = "id"
			}
			if t.scope == own || t.name == "tenants" {
				if json.Unmarshal(v[key], &id) != nil || id != tenant {
					return ErrScope
				}
			}
			if t.name == "project_jobs" {
				var status string
				_ = json.Unmarshal(v["status"], &status)
				if status != "completed" && status != "failed" && status != "revoked" {
					return ErrActive
				}
			}
		}
	}
	return nil
}
func columns(ctx context.Context, tx pgx.Tx, name string) ([]string, error) {
	rows, err := tx.Query(ctx, "SELECT attname FROM pg_attribute WHERE attrelid=$1::regclass AND attnum>0 AND NOT attisdropped AND attgenerated='' ORDER BY attnum", name)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// Import atomically verifies the destination by re-exporting its complete
// scope. A non-empty base is mandatory for replacing an existing frozen company.
func Import(ctx context.Context, pool *pgxpool.Pool, tenant string, b Bundle, base string) error {
	if err := b.Validate(tenant); err != nil {
		return err
	}
	var err error
	b, err = upgradeBundle(b)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,7182))", tenant); err != nil {
			return err
		}
		// Restored rows carry their own notifications; triggers must not add more.
		if _, err := tx.Exec(ctx, "SELECT set_config('infralink.restoring','on',true)"); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM tenants WHERE id::text=$1)", tenant).Scan(&exists); err != nil {
			return err
		}
		if exists {
			var frozen bool
			if err := tx.QueryRow(ctx, "SELECT migration_frozen FROM tenants WHERE id=$1 FOR UPDATE", tenant).Scan(&frozen); err != nil {
				return err
			}
			if !frozen {
				return ErrChanged
			}
			current, err := exportTx(ctx, tx, tenant)
			if err != nil {
				return err
			}
			if current.Digest == b.Digest {
				return nil
			}
			if base == "" || current.Digest != base {
				return ErrChanged
			}
			if _, err = tx.Exec(ctx, "UPDATE tenants SET migration_frozen=false WHERE id=$1", tenant); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "DELETE FROM sessions WHERE tenant_id=$1", tenant); err != nil {
				return err
			}
			for i := len(tables) - 1; i >= 0; i-- {
				t := tables[i]
				if t.name == "identities" || t.name == "tenants" {
					continue
				}
				if _, err = tx.Exec(ctx, "DELETE FROM "+t.name+" WHERE "+t.scope, tenant); err != nil {
					return fmt.Errorf("replace %s: %w", t.name, err)
				}
			}
		}
		for _, t := range tables {
			list := b.Tables[t.name]
			if len(list) == 0 {
				continue
			}
			cols, err := columns(ctx, tx, t.name)
			if err != nil {
				return err
			}
			var names, expr []string
			for _, col := range cols {
				safe := pgx.Identifier{col}.Sanitize()
				names = append(names, safe)
				v := "r." + safe
				switch {
				case col == "email" && t.name == "identities":
					v = "''"
				case col == "migration_frozen" && t.name == "tenants":
					v = "false"
				case col == "buyer_hash" && t.name == "billing_orders":
					v = "decode(replace(gen_random_uuid()::text,'-',''),'hex')"
				case col == "session_hash" && t.name == "project_jobs":
					v = "'\\x'::bytea"
				}
				expr = append(expr, v)
			}
			conflict := ""
			switch t.name {
			case "tenants", "identities":
				conflict = " ON CONFLICT DO NOTHING"
			case "project_streams":
				conflict = " ON CONFLICT(tenant_id,project_id) DO UPDATE SET cursor=excluded.cursor"
			}
			payload, err := json.Marshal(list)
			if err != nil {
				return err
			}
			sql := "INSERT INTO " + t.name + "(" + strings.Join(names, ",") + ") OVERRIDING SYSTEM VALUE SELECT " + strings.Join(expr, ",") + " FROM jsonb_populate_recordset(NULL::" + t.name + ",$1::jsonb) r" + conflict
			if _, err = tx.Exec(ctx, sql, payload); err != nil {
				return fmt.Errorf("import %s: %w", t.name, err)
			}
		}
		actual, err := exportTx(ctx, tx, tenant)
		if err != nil {
			return err
		}
		if actual.Digest != b.Digest {
			return ErrScope
		}
		// Ensure a subsequent local entry never reuses an imported history position.
		if len(b.Tables["planning_history"]) > 0 {
			if _, err = tx.Exec(ctx, "LOCK TABLE planning_history IN SHARE ROW EXCLUSIVE MODE"); err != nil {
				return err
			}
			var next int64
			if err = tx.QueryRow(ctx, "SELECT greatest(coalesce(max(entry_id),0),(SELECT last_value FROM planning_history_entry_id_seq))+1 FROM planning_history").Scan(&next); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, fmt.Sprintf("ALTER SEQUENCE planning_history_entry_id_seq RESTART WITH %d", next)); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, "UPDATE tenants SET migration_frozen=true WHERE id=$1", tenant); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO transfer_receipts VALUES($1,$2,now()) ON CONFLICT DO NOTHING", tenant, b.Digest)
		return err
	})
}

// Counts are safe to include in a synthetic rehearsal report.
func (b Bundle) Counts() []string {
	var out []string
	for k, rows := range b.Tables {
		out = append(out, fmt.Sprintf("%s=%d", k, len(rows)))
	}
	sort.Strings(out)
	return out
}
