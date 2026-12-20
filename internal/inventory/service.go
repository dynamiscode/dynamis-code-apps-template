package inventory

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

var (
	ErrInvalidInput = errors.New("invalid inventory input")
	ErrConflict     = errors.New("inventory conflict")
	ErrNotTracked   = errors.New("inventory not tracked")
)

type Stock struct {
	EntryID   catalog.EntryID `json:"entryId"`
	Unit      string          `json:"unit"`
	Quantity  int64           `json:"quantity"`
	Threshold *int64          `json:"threshold"`
	Revision  int64           `json:"revision"`
}

type Movement struct {
	ID          int64           `json:"id"`
	EntryID     catalog.EntryID `json:"entryId"`
	Quantity    int64           `json:"quantity"`
	EffectiveOn string          `json:"effectiveOn"`
	Reason      string          `json:"reason"`
	Kind        string          `json:"kind"`
	CreatedBy   identity.UserID `json:"createdBy"`
	CreatedAt   string          `json:"createdAt"`
}

type EnableInput struct {
	Unit         string
	Quantity     int64
	Threshold    *int64
	EffectiveOn  string
	OperationKey string
}

type AdjustInput struct {
	Quantity         int64
	EffectiveOn      string
	Reason           string
	OperationKey     string
	ExpectedRevision int64
}

type Service struct {
	db   *sql.DB
	auth *identity.Service
}

func NewService(db *sql.DB, auth *identity.Service) *Service { return &Service{db: db, auth: auth} }

func InUse(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entry catalog.EntryID) (bool, error) {
	var installed bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations_streamed WHERE stream='template' AND migration_id=$1)`, database.MigrationInventoryID).Scan(&installed); err != nil {
		return false, err
	}
	if !installed {
		return false, nil
	}
	var exists bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_stock WHERE workspace_id=$1 AND entry_id=$2)`, workspace, entry).Scan(&exists)
	return exists, err
}

func (s *Service) authorize(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, permissions ...identity.Permission) error {
	for _, permission := range permissions {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if err != nil || !plan.Allows(identity.ResourceAttributes{}) {
			return identity.ErrForbidden
		}
	}
	for _, feature := range []string{"catalog", "transactions", "finance", "inventory"} {
		available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspace, feature)
		if err != nil {
			return err
		}
		if !available {
			return identity.ErrForbidden
		}
	}
	return nil
}

func (s *Service) adjustmentAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID) error {
	if err := s.authorize(ctx, tx, actor, workspace, "inventory:read", "catalog_entries:read", "inventory:update"); err != nil {
		return err
	}
	var role identity.Role
	if err := tx.QueryRowContext(ctx, `SELECT role FROM workspace_members WHERE workspace_id=$1 AND user_id=$2`, workspace, actor.UserID).Scan(&role); errors.Is(err, sql.ErrNoRows) {
		return identity.ErrForbidden
	} else if err != nil {
		return err
	}
	if role != identity.Owner && role != identity.Admin {
		return identity.ErrForbidden
	}
	return nil
}

func (s *Service) can(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, adjust bool) (bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if adjust {
		err = s.adjustmentAccess(ctx, tx, actor, workspace)
	} else {
		err = s.authorize(ctx, tx, actor, workspace, "inventory:read", "catalog_entries:read", "inventory:create")
	}
	if errors.Is(err, identity.ErrForbidden) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
func (s *Service) CanEnable(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) (bool, error) {
	return s.can(ctx, actor, workspace, false)
}
func (s *Service) CanAdjust(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) (bool, error) {
	return s.can(ctx, actor, workspace, true)
}

func validText(v string, max int) bool {
	if v == "" || !utf8.ValidString(v) || utf8.RuneCountInString(v) > max {
		return false
	}
	for _, r := range v {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
func validDate(v string) bool {
	d, err := time.Parse("2006-01-02", v)
	return err == nil && d.Format("2006-01-02") == v
}
func today(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID) (string, error) {
	var zone string
	if err := tx.QueryRowContext(ctx, `SELECT time_zone FROM workspaces WHERE id=$1`, workspace).Scan(&zone); err != nil {
		return "", err
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return "", err
	}
	return time.Now().In(loc).Format("2006-01-02"), nil
}
func stock(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entry catalog.EntryID) (Stock, error) {
	var v Stock
	day, err := today(ctx, tx, workspace)
	if err != nil {
		return v, err
	}
	err = tx.QueryRowContext(ctx, `SELECT s.entry_id,s.unit,s.threshold,s.revision,COALESCE((SELECT SUM(m.quantity) FROM inventory_movements m WHERE m.workspace_id=s.workspace_id AND m.entry_id=s.entry_id AND m.effective_on <= $3),0) FROM inventory_stock s WHERE s.workspace_id=$1 AND s.entry_id=$2`, workspace, entry, day).Scan(&v.EntryID, &v.Unit, &v.Threshold, &v.Revision, &v.Quantity)
	if errors.Is(err, sql.ErrNoRows) {
		return v, ErrNotTracked
	}
	return v, err
}
func entryExists(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entry catalog.EntryID, active bool) error {
	var exists bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM catalog_entries WHERE workspace_id=$1 AND id=$2 AND ($3 = FALSE OR archived_at IS NULL))`, workspace, entry, active).Scan(&exists)
	if err != nil {
		return err
	}
	if !exists {
		return identity.ErrNotFound
	}
	return nil
}
func (s *Service) Get(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID) (Stock, []Movement, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Stock{}, nil, err
	}
	defer tx.Rollback()
	if err = s.authorize(ctx, tx, actor, workspace, "inventory:read", "catalog_entries:read"); err != nil {
		return Stock{}, nil, err
	}
	if err = entryExists(ctx, tx, workspace, entry, false); err != nil {
		return Stock{}, nil, err
	}
	v, err := stock(ctx, tx, workspace, entry)
	if err != nil {
		return Stock{}, nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,entry_id,quantity,effective_on,reason,kind,created_by,created_at FROM inventory_movements WHERE workspace_id=$1 AND entry_id=$2 ORDER BY effective_on DESC,id DESC`, workspace, entry)
	if err != nil {
		return Stock{}, nil, err
	}
	movements := []Movement{}
	for rows.Next() {
		var m Movement
		if err = rows.Scan(&m.ID, &m.EntryID, &m.Quantity, &m.EffectiveOn, &m.Reason, &m.Kind, &m.CreatedBy, &m.CreatedAt); err != nil {
			rows.Close()
			return Stock{}, nil, err
		}
		movements = append(movements, m)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return Stock{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return Stock{}, nil, err
	}
	return v, movements, nil
}
func retry(ctx context.Context, f func() (Stock, error)) (Stock, error) {
	for n := 0; ; n++ {
		v, err := f()
		var state interface{ SQLState() string }
		if n >= 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505" && state.SQLState() != "40P01") {
			return v, err
		}
		if err = ctx.Err(); err != nil {
			return Stock{}, err
		}
	}
}
func (s *Service) Enable(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, in EnableInput) (Stock, error) {
	in.Unit = strings.TrimSpace(in.Unit)
	in.OperationKey = strings.TrimSpace(in.OperationKey)
	if !validText(in.Unit, 100) || !validText(in.OperationKey, 200) || in.Quantity < 0 || (in.Threshold != nil && *in.Threshold < 0) || !validDate(in.EffectiveOn) {
		return Stock{}, ErrInvalidInput
	}
	return retry(ctx, func() (Stock, error) { return s.enable(ctx, actor, workspace, entry, in) })
}
func (s *Service) enable(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, in EnableInput) (Stock, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Stock{}, err
	}
	defer tx.Rollback()
	if err = s.authorize(ctx, tx, actor, workspace, "inventory:read", "catalog_entries:read", "inventory:create"); err != nil {
		return Stock{}, err
	}
	var existingEntry catalog.EntryID
	var unit string
	var threshold *int64
	var qty, resultQty, rev int64
	var date, kind string
	var by identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT m.entry_id,s.unit,s.threshold,m.quantity,m.effective_on,m.kind,m.created_by,m.result_quantity,m.result_revision FROM inventory_movements m JOIN inventory_stock s ON s.workspace_id=m.workspace_id AND s.entry_id=m.entry_id WHERE m.workspace_id=$1 AND m.operation_key=$2`, workspace, in.OperationKey).Scan(&existingEntry, &unit, &threshold, &qty, &date, &kind, &by, &resultQty, &rev)
	if err == nil {
		if existingEntry != entry || unit != in.Unit || !equalThreshold(threshold, in.Threshold) || qty != in.Quantity || date != in.EffectiveOn || kind != "opening" || by != actor.UserID {
			return Stock{}, ErrConflict
		}
		if err = tx.Commit(); err != nil {
			return Stock{}, err
		}
		return Stock{entry, unit, resultQty, threshold, rev}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Stock{}, err
	}
	var costOperation bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_cost_lot_revisions WHERE workspace_id=$1 AND operation_key=$2)`, workspace, in.OperationKey).Scan(&costOperation); err != nil {
		return Stock{}, err
	}
	if costOperation {
		return Stock{}, ErrConflict
	}
	if err = entryExists(ctx, tx, workspace, entry, true); err != nil {
		return Stock{}, err
	}
	var exists bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_stock WHERE workspace_id=$1 AND entry_id=$2)`, workspace, entry).Scan(&exists); err != nil {
		return Stock{}, err
	}
	if exists {
		return Stock{}, ErrConflict
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO inventory_stock(workspace_id,entry_id,unit,threshold,opening_on) VALUES($1,$2,$3,$4,$5)`, workspace, entry, in.Unit, in.Threshold, in.EffectiveOn); err != nil {
		return Stock{}, err
	}
	day, err := today(ctx, tx, workspace)
	if err != nil {
		return Stock{}, err
	}
	resultQty = 0
	if in.EffectiveOn <= day {
		resultQty = in.Quantity
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO inventory_movements(workspace_id,entry_id,quantity,effective_on,reason,kind,created_by,created_at,operation_key,expected_revision,result_quantity,result_revision) VALUES($1,$2,$3,$4,'','opening',$5,$6,$7,0,$8,1)`, workspace, entry, in.Quantity, in.EffectiveOn, actor.UserID, time.Now().UTC().Format(time.RFC3339Nano), in.OperationKey, resultQty)
	if err != nil {
		return Stock{}, err
	}
	if err = tx.Commit(); err != nil {
		return Stock{}, err
	}
	return Stock{entry, in.Unit, resultQty, in.Threshold, 1}, nil
}
func equalThreshold(a, b *int64) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}
func (s *Service) Adjust(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, in AdjustInput) (Stock, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	in.OperationKey = strings.TrimSpace(in.OperationKey)
	if in.Quantity == 0 || in.ExpectedRevision < 1 || !validDate(in.EffectiveOn) || !validText(in.Reason, 1000) || !validText(in.OperationKey, 200) {
		return Stock{}, ErrInvalidInput
	}
	return retry(ctx, func() (Stock, error) { return s.adjust(ctx, actor, workspace, entry, in) })
}
func (s *Service) adjust(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, in AdjustInput) (Stock, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Stock{}, err
	}
	defer tx.Rollback()
	if err = s.adjustmentAccess(ctx, tx, actor, workspace); err != nil {
		return Stock{}, err
	}
	var id catalog.EntryID
	var qty, expected, resultQty, resultRev int64
	var date, reason, kind, unit string
	var threshold *int64
	var by identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT m.entry_id,m.quantity,m.effective_on,m.reason,m.kind,m.created_by,m.expected_revision,m.result_quantity,m.result_revision,s.unit,s.threshold FROM inventory_movements m JOIN inventory_stock s ON s.workspace_id=m.workspace_id AND s.entry_id=m.entry_id WHERE m.workspace_id=$1 AND m.operation_key=$2`, workspace, in.OperationKey).Scan(&id, &qty, &date, &reason, &kind, &by, &expected, &resultQty, &resultRev, &unit, &threshold)
	if err == nil {
		var purchase bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_purchases WHERE workspace_id=$1 AND operation_key=$2)`, workspace, in.OperationKey).Scan(&purchase); err != nil {
			return Stock{}, err
		}
		if purchase || id != entry || qty != in.Quantity || date != in.EffectiveOn || reason != in.Reason || kind != "adjustment" || by != actor.UserID || expected != in.ExpectedRevision {
			return Stock{}, ErrConflict
		}
		if err = tx.Commit(); err != nil {
			return Stock{}, err
		}
		return Stock{entry, unit, resultQty, threshold, resultRev}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Stock{}, err
	}
	var costOperation bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_cost_lot_revisions WHERE workspace_id=$1 AND operation_key=$2)`, workspace, in.OperationKey).Scan(&costOperation); err != nil {
		return Stock{}, err
	}
	if costOperation {
		return Stock{}, ErrConflict
	}
	if err = entryExists(ctx, tx, workspace, entry, true); err != nil {
		return Stock{}, err
	}
	var opening string
	var revision int64
	err = tx.QueryRowContext(ctx, `SELECT unit,threshold,opening_on,revision FROM inventory_stock WHERE workspace_id=$1 AND entry_id=$2`, workspace, entry).Scan(&unit, &threshold, &opening, &revision)
	if errors.Is(err, sql.ErrNoRows) {
		return Stock{}, ErrNotTracked
	}
	if err != nil {
		return Stock{}, err
	}
	if in.EffectiveOn < opening {
		return Stock{}, ErrInvalidInput
	}
	if revision != in.ExpectedRevision {
		return Stock{}, ErrConflict
	}
	res, err := tx.ExecContext(ctx, `UPDATE inventory_stock SET revision=revision+1 WHERE workspace_id=$1 AND entry_id=$2 AND revision=$3`, workspace, entry, revision)
	if err != nil {
		return Stock{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Stock{}, err
	}
	if n != 1 {
		return Stock{}, ErrConflict
	}
	if in.Quantity < 0 {
		var costed bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_purchase_lots WHERE workspace_id=$1 AND entry_id=$2 AND effective_on<=$3) OR EXISTS(SELECT 1 FROM inventory_cost_lots WHERE workspace_id=$1 AND entry_id=$2)`, workspace, entry, in.EffectiveOn).Scan(&costed); err != nil {
			return Stock{}, err
		}
		if costed {
			return Stock{}, ErrConflict
		}
	}
	// Insert first so every effective-date balance is checked against the proposed history.
	_, err = tx.ExecContext(ctx, `INSERT INTO inventory_movements(workspace_id,entry_id,quantity,effective_on,reason,kind,created_by,created_at,operation_key,expected_revision,result_quantity,result_revision) VALUES($1,$2,$3,$4,$5,'adjustment',$6,$7,$8,$9,0,$10)`, workspace, entry, in.Quantity, in.EffectiveOn, in.Reason, actor.UserID, time.Now().UTC().Format(time.RFC3339Nano), in.OperationKey, revision, revision+1)
	if err != nil {
		return Stock{}, err
	}
	var negative bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM (SELECT SUM(quantity) OVER (ORDER BY effective_on,id ROWS UNBOUNDED PRECEDING) AS balance FROM inventory_movements WHERE workspace_id=$1 AND entry_id=$2) balances WHERE balance<0)`, workspace, entry).Scan(&negative)
	if err != nil {
		return Stock{}, err
	}
	if negative {
		return Stock{}, ErrConflict
	}
	v, err := stock(ctx, tx, workspace, entry)
	if err != nil {
		return Stock{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE inventory_movements SET result_quantity=$1 WHERE workspace_id=$2 AND operation_key=$3`, v.Quantity, workspace, in.OperationKey); err != nil {
		return Stock{}, err
	}
	if err = tx.Commit(); err != nil {
		return Stock{}, err
	}
	return v, nil
}
