package editor

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/besart951/go_infra_link/backend/access"
	"github.com/jackc/pgx/v5"
)

func (s Store) templateBody(ctx context.Context, token, project, id, rawVersion string) (json.RawMessage, error) {
	var body json.RawMessage
	if !uuidText(id) {
		return body, access.ErrInput
	}
	version, err := strconv.Atoi(rawVersion)
	if err != nil || version < 1 || version > 2147483647 {
		return body, access.ErrInput
	}
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		a, err := access.Scope(ctx, tx, token, project)
		if err != nil {
			return err
		}
		if !a.CanWrite {
			return access.ErrDenied
		}
		err = tx.QueryRow(ctx, `SELECT body FROM template_versions
            WHERE tenant_id=$1 AND project_id=$2 AND template_id=$3 AND version=$4`, a.Tenant, a.Project, id, version).Scan(&body)
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrDenied
		}
		if err == nil {
			body, err = refreshTemplateBody(ctx, tx, a.Tenant, body)
		}
		return err
	})
	return body, err
}
