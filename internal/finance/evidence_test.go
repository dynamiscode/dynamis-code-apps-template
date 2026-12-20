package finance

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	platformid "example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/portability"
)

func TestFinanceEvidenceMetadataSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testFinanceEvidenceMetadata(t, newReceiptFixture(t, db, config.SQLite), config.SQLite)
}

func TestFinanceEvidenceMetadataPostgres(t *testing.T) {
	testFinanceEvidenceMetadata(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres), config.Postgres)
}

func testFinanceEvidenceMetadata(t *testing.T, f receiptFixture, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	insertFile := func(workspace identity.WorkspaceID, owner identity.UserID, name, status string) int64 {
		var id int64
		if err := f.db.QueryRowContext(ctx, `INSERT INTO files(workspace_id,owner_user_id,object_key,original_name,detected_mime,size,status,created_at,updated_at) VALUES($1,$2,$3,$4,'text/plain',12,$5,'2020-01-01','2020-01-01') RETURNING id`, workspace, owner, name, name, status).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	fileID := insertFile(f.workspace, f.actor.UserID, "statement.txt", "ready")
	card, err := f.service.CreateCard(ctx, f.actor, f.workspace, CardCreateInput{Name: "Evidence card", Currency: "USD", Amount: "10.00", Locale: "en", OpeningOn: "2020-01-01", Reference: "Opening statement", Reason: "Onboarding", Attested: true, EvidenceFileID: fileID, OperationKey: "evidence-card"})
	if err != nil {
		t.Fatal(err)
	}
	detail, _, err := f.service.GetCard(ctx, f.actor, f.workspace, card.ID)
	if err != nil || detail.EvidenceAvailable == nil || !*detail.EvidenceAvailable || detail.EvidenceFileID != fileID {
		t.Fatalf("authorized card evidence: %+v %v", detail, err)
	}
	other, err := f.auth.CreateWorkspace(ctx, f.actor, identity.WorkspaceCreateInput{Name: "Other evidence"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := f.auth.Authorize(ctx, f.actor.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	foreignFile := insertFile(other, otherActor.UserID, "foreign-secret.txt", "ready")
	// The ledger keeps the record while a foreign or failed object becomes unavailable.
	if _, err = f.db.ExecContext(ctx, `UPDATE finance_cards SET evidence_file_id=$1 WHERE workspace_id=$2 AND id=$3`, foreignFile, f.workspace, card.ID); err != nil {
		t.Fatal(err)
	}
	detail, _, err = f.service.GetCard(ctx, f.actor, f.workspace, card.ID)
	if err != nil || detail.EvidenceAvailable == nil || *detail.EvidenceAvailable || detail.EvidenceFileID != 0 {
		t.Fatalf("foreign card evidence leaked: %+v %v", detail, err)
	}
	if _, err = f.db.ExecContext(ctx, `UPDATE finance_cards SET evidence_file_id=$1 WHERE workspace_id=$2 AND id=$3`, fileID, f.workspace, card.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = f.db.ExecContext(ctx, `UPDATE files SET status='failed' WHERE workspace_id=$1 AND id=$2`, f.workspace, fileID); err != nil {
		t.Fatal(err)
	}
	detail, _, err = f.service.GetCard(ctx, f.actor, f.workspace, card.ID)
	if err != nil || detail.EvidenceAvailable == nil || *detail.EvidenceAvailable || detail.EvidenceFileID != 0 {
		t.Fatalf("failed card evidence leaked: %+v %v", detail, err)
	}
	if _, err = f.db.ExecContext(ctx, `UPDATE files SET status='ready' WHERE workspace_id=$1 AND id=$2`, f.workspace, fileID); err != nil {
		t.Fatal(err)
	}

	var collectionID int64
	if err = f.db.QueryRowContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,'USD','2021-01-01','stripe','acct_evidence','test','payment_intent','pi_evidence','Historical collection','evidence-collection','hash',$3,'2021') RETURNING id`, f.workspace, f.receivable.ID, f.actor.UserID).Scan(&collectionID); err != nil {
		t.Fatal(err)
	}
	if err = f.service.AttestStripeCollection(ctx, f.actor, f.workspace, collectionID, StripeCollectionAttestation{Amount: "10.00", Currency: "USD", Locale: "en", EvidenceReference: "Statement", Reason: "Reviewed", Attested: true, OperationKey: "evidence-attestation", FileID: fileID}); err != nil {
		t.Fatal(err)
	}
	attestations, err := f.service.ListCollectionAttestations(ctx, f.actor, f.workspace, collectionID)
	if err != nil || len(attestations) != 1 || attestations[0].EvidenceReference != "Statement" || attestations[0].FileID != platformid.EncodeKey(platformid.TypeFile, fileID) || attestations[0].File == nil || attestations[0].File.OriginalName != "statement.txt" || attestations[0].File.Size != 12 || attestations[0].File.DetectedMIME == nil || *attestations[0].File.DetectedMIME != "text/plain" {
		t.Fatalf("authorized collection evidence: %+v %v", attestations, err)
	}
	if _, err = f.db.ExecContext(ctx, `UPDATE files SET status='failed' WHERE workspace_id=$1 AND id=$2`, f.workspace, fileID); err != nil {
		t.Fatal(err)
	}
	attestations, err = f.service.ListCollectionAttestations(ctx, f.actor, f.workspace, collectionID)
	if err != nil || len(attestations) != 1 || attestations[0].EvidenceAvailable == nil || *attestations[0].EvidenceAvailable || attestations[0].FileID != "" || attestations[0].File != nil {
		t.Fatalf("unavailable collection evidence: %+v %v", attestations, err)
	}
	if _, err = f.db.ExecContext(ctx, `UPDATE files SET status='ready' WHERE workspace_id=$1 AND id=$2`, f.workspace, fileID); err != nil {
		t.Fatal(err)
	}
	if _, err = f.db.ExecContext(ctx, `UPDATE finance_stripe_collection_attestations SET file_id=$1 WHERE workspace_id=$2 AND collection_id=$3`, foreignFile, f.workspace, collectionID); err != nil {
		t.Fatal(err)
	}
	attestations, err = f.service.ListCollectionAttestations(ctx, f.actor, f.workspace, collectionID)
	if err != nil || len(attestations) != 1 || attestations[0].EvidenceAvailable == nil || *attestations[0].EvidenceAvailable || attestations[0].FileID != "" || attestations[0].File != nil {
		t.Fatalf("foreign collection evidence leaked: %+v %v", attestations, err)
	}
	if _, err = f.service.ListCollectionAttestations(ctx, otherActor, other, collectionID); !errors.Is(err, identity.ErrNotFound) && !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("cross-workspace collection evidence: %+v %v", attestations, err)
	}
	if _, err = f.db.ExecContext(ctx, `UPDATE finance_stripe_collection_attestations SET file_id=$1 WHERE workspace_id=$2 AND collection_id=$3`, fileID, f.workspace, collectionID); err != nil {
		t.Fatal(err)
	}

	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections, _, err := f.service.exportCards(ctx, tx, f.actor, f.workspace, nil, 0, 1000)
	if err != nil {
		t.Fatal(err)
	}
	encodedCards, err := json.Marshal(sections["financeCards"])
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{`"evidenceFileId":"` + platformid.EncodeKey(platformid.TypeFile, fileID) + `"`, `"evidenceAvailable":true`, `"originalName":"statement.txt"`, `"detectedMime":"text/plain"`, `"size":12`} {
		if !strings.Contains(string(encodedCards), expected) {
			t.Fatalf("card evidence export missing %s: %s", expected, encodedCards)
		}
	}
	if strings.Contains(string(encodedCards), "foreign-secret") {
		t.Fatalf("card export disclosed foreign file metadata: %s", encodedCards)
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	tx, err = f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	providerSections, _, err := f.service.exportProviderSettlements(ctx, tx, f.actor, f.workspace, 1000)
	if err != nil {
		t.Fatal(err)
	}
	encodedProvider, err := json.Marshal(providerSections["financeStripeCollectionAttestations"])
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{`"evidenceReference":"Statement"`, `"fileId":"` + platformid.EncodeKey(platformid.TypeFile, fileID) + `"`, `"originalName":"statement.txt"`, `"size":12`} {
		if !strings.Contains(string(encodedProvider), expected) {
			t.Fatalf("provider evidence export missing %s: %s", expected, encodedProvider)
		}
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}

	exportService := portability.NewService(f.db, driver, f.auth, 1000, 4<<20, nil)
	exportService.AddSource(f.service)
	encoded, err := exportService.Export(ctx, f.actor, f.workspace, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Excluded []string `json:"excluded"`
		Warnings []string `json:"warnings"`
		Files    []any    `json:"files"`
	}
	if err = json.Unmarshal(encoded, &document); err != nil {
		t.Fatal(err)
	}
	var fileBytes, warning bool
	for _, item := range document.Excluded {
		fileBytes = fileBytes || item == "fileBytes"
	}
	for _, item := range document.Warnings {
		warning = warning || strings.Contains(strings.ToLower(item), "file") && strings.Contains(strings.ToLower(item), "excluded")
	}
	if !fileBytes || !warning {
		t.Fatalf("export lacks file bytes warning or exclusion: %+v", document)
	}
	if !strings.Contains(string(encoded), `"evidenceFileId":"`+platformid.EncodeKey(platformid.TypeFile, fileID)+`"`) || strings.Contains(string(encoded), "foreign-secret") {
		t.Fatalf("workspace export evidence metadata mismatch: %s", encoded)
	}
}
