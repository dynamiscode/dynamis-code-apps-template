package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type SupplierID int64

func (v SupplierID) String() string               { return id.EncodeKey(id.TypeSupplier, int64(v)) }
func (v SupplierID) MarshalJSON() ([]byte, error) { return json.Marshal(v.String()) }
func ParseSupplierID(value string) (SupplierID, error) {
	key, err := id.DecodeKey(id.TypeSupplier, value)
	return SupplierID(key), err
}

type Supplier struct {
	ID       SupplierID `json:"id"`
	Name     string     `json:"name"`
	Email    string     `json:"email"`
	Phone    string     `json:"phone"`
	Notes    string     `json:"notes"`
	Archived bool       `json:"archived"`
	Revision int64      `json:"revision"`
}
type SupplierInput struct{ Name, Email, Phone, Notes string }
type SupplierClientLink struct {
	ClientID clients.ClientID `json:"clientId"`
	Name     string           `json:"name"`
}

func supplierInput(input SupplierInput) (SupplierInput, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Email = strings.TrimSpace(input.Email)
	input.Phone = strings.TrimSpace(input.Phone)
	input.Notes = strings.TrimSpace(input.Notes)
	if input.Name == "" || !validText(input.Name, 200) || !validText(input.Email, 320) || !validText(input.Phone, 100) || !validText(input.Notes, 5000) {
		return input, ErrInvalidInput
	}
	return input, nil
}
func scanSupplier(row interface{ Scan(...any) error }) (Supplier, error) {
	var v Supplier
	err := row.Scan(&v.ID, &v.Name, &v.Email, &v.Phone, &v.Notes, &v.Archived, &v.Revision)
	if errors.Is(err, sql.ErrNoRows) {
		err = identity.ErrNotFound
	}
	return v, err
}

const supplierFields = `id, name, email, phone, notes, archived, revision`

func (s *Service) ListSuppliers(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, archived bool) ([]Supplier, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.authorize(ctx, tx, actor, workspace, "suppliers:read"); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+supplierFields+` FROM suppliers WHERE workspace_id = $1 AND archived = $2 ORDER BY name, id`, workspace, archived)
	if err != nil {
		return nil, err
	}
	values := []Supplier{}
	for rows.Next() {
		value, err := scanSupplier(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return values, nil
}

func (s *Service) supplierLinks(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, supplier SupplierID) ([]SupplierClientLink, error) {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "clients:read")
	if errors.Is(err, identity.ErrForbidden) {
		return []SupplierClientLink{}, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT c.id, c.display_name, c.created_by_user_id FROM supplier_client_links l JOIN clients c ON c.id = l.client_id AND c.workspace_id = l.workspace_id WHERE l.workspace_id = $1 AND l.supplier_id = $2 ORDER BY c.id`, workspace, supplier)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []SupplierClientLink{}
	for rows.Next() {
		var link SupplierClientLink
		var creator sql.NullInt64
		if err := rows.Scan(&link.ClientID, &link.Name, &creator); err != nil {
			return nil, err
		}
		if plan.Allows(identity.ResourceAttributes{CreatedBy: identity.UserID(creator.Int64)}) {
			result = append(result, link)
		}
	}
	return result, rows.Err()
}
func (s *Service) GetSupplier(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, supplier SupplierID) (Supplier, []SupplierClientLink, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Supplier{}, nil, err
	}
	defer tx.Rollback()
	if err := s.authorize(ctx, tx, actor, workspace, "suppliers:read"); err != nil {
		return Supplier{}, nil, err
	}
	value, err := scanSupplier(tx.QueryRowContext(ctx, `SELECT `+supplierFields+` FROM suppliers WHERE workspace_id = $1 AND id = $2`, workspace, supplier))
	if err != nil {
		return Supplier{}, nil, err
	}
	links, err := s.supplierLinks(ctx, tx, actor, workspace, supplier)
	if err != nil {
		return Supplier{}, nil, err
	}
	if err := tx.Commit(); err != nil {
		return Supplier{}, nil, err
	}
	return value, links, nil
}
func (s *Service) CreateSupplier(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input SupplierInput) (Supplier, error) {
	input, err := supplierInput(input)
	if err != nil {
		return Supplier{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Supplier{}, err
	}
	defer tx.Rollback()
	if err := s.authorize(ctx, tx, actor, workspace, "suppliers:create"); err != nil {
		return Supplier{}, err
	}
	readErr := s.authorize(ctx, tx, actor, workspace, "suppliers:read")
	if readErr != nil && !errors.Is(readErr, identity.ErrForbidden) {
		return Supplier{}, readErr
	}
	value, err := scanSupplier(tx.QueryRowContext(ctx, `INSERT INTO suppliers (workspace_id, name, email, phone, notes) VALUES ($1,$2,$3,$4,$5) RETURNING `+supplierFields, workspace, input.Name, input.Email, input.Phone, input.Notes))
	if err != nil {
		return Supplier{}, err
	}
	if err := tx.Commit(); err != nil {
		return Supplier{}, err
	}
	if readErr != nil {
		return Supplier{}, nil
	}
	return value, nil
}
func (s *Service) UpdateSupplier(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, supplier SupplierID, revision int64, input SupplierInput, archived bool) error {
	input, err := supplierInput(input)
	if err != nil || revision < 1 {
		return ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.authorize(ctx, tx, actor, workspace, "suppliers:update"); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE suppliers SET name=$1, email=$2, phone=$3, notes=$4, archived=$5, revision=revision+1 WHERE workspace_id=$6 AND id=$7 AND revision=$8`, input.Name, input.Email, input.Phone, input.Notes, archived, workspace, supplier, revision)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrConflict
	}
	return tx.Commit()
}
func (s *Service) LinkSupplierClient(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, supplier SupplierID, revision int64, clientID clients.ClientID) error {
	if revision < 1 || clientID < 1 {
		return ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.authorize(ctx, tx, actor, workspace, "suppliers:update"); err != nil {
		return err
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "clients:read")
	if err != nil {
		return identity.ErrForbidden
	}
	var creator sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT created_by_user_id FROM clients WHERE workspace_id=$1 AND id=$2`, workspace, clientID).Scan(&creator)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !plan.Allows(identity.ResourceAttributes{CreatedBy: identity.UserID(creator.Int64)}) {
		return identity.ErrForbidden
	}
	result, err := tx.ExecContext(ctx, `UPDATE suppliers SET revision=revision+1 WHERE workspace_id=$1 AND id=$2 AND revision=$3 AND archived=FALSE`, workspace, supplier, revision)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrConflict
	}
	result, err = tx.ExecContext(ctx, `INSERT INTO supplier_client_links (workspace_id,supplier_id,client_id) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, workspace, supplier, clientID)
	if err != nil {
		return err
	}
	n, err = result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrConflict
	}
	return tx.Commit()
}
