package uiapi

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/intake"
	"example.com/dynamis-code/apps-template/internal/listprefs"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
)

const prefix = "/_internal/ui/v1"

type Handler struct {
	logger                  *slog.Logger
	exposure                func(string) bool
	identity                *identity.Service
	notificationEvents      http.HandlerFunc
	clientEvents            http.HandlerFunc
	home                    *engagement.Service
	oidc                    *identity.OIDCRegistry
	intake                  *intake.Service
	secret                  string
	origin                  string
	setupTokenHash          string
	resetMailer             appmail.Sender
	resetCatalog            *i18n.Catalog
	resetPublicURL          string
	presetMailer            appmail.Sender
	presetCatalog           *i18n.Catalog
	presetPublicURL         string
	presetDeliveryEnabled   bool
	mcpResource             string
	files                   fileCopyService
	managedConnections      managedConnectionService
	inviteMailer            appmail.Sender
	inviteCatalog           *i18n.Catalog
	invitePublicURL         string
	webhooks                webhookService
	workspaceEmail          workspaceEmailService
	ai                      aiSettingsService
	aiCatalog               aiCatalogService
	aiProviders             aiProviderConnectionService
	assistant               assistantService
	workerSecret            string
	reminderAuthority       reminderAuthorityService
	provisioningPublicURL   string
	workspaceExport         workspaceExportService
	catalog                 workspaceCatalogService
	catalogCurrencies       workspaceCatalogCurrencies
	inventory               inventoryService
	purchases               inventoryPurchaseService
	paymentMethods          paymentMethodService
	transactions            transactionService
	txnClients              transactionClients
	transactionSettings     transactionSettingsService
	financeAccounts         financeAccountService
	financeCards            financeCardService
	financePosition         financePositionService
	financeReports          financeReportService
	inventoryReports        inventoryReportService
	receivables             receivableService
	debts                   debtService
	payables                payableService
	expectedExpenses        expectedExpenseService
	financeStripe           stripeService
	suppliers               supplierService
	expenseCategories       expenseCategoryService
	currencySettings        currencySettingsService
	schedulingResources     schedulingResourcesService
	schedulingBookings      schedulingBookingsService
	schedulingClients       schedulingClientsService
	schedulingCatalog       schedulingCatalogService
	groupScheduling         groupSchedulingService
	followUps               followUpService
	newClient               clientCreateService
	clientsList             clientsListService
	engagementsList         engagementsListService
	engagementDetail        engagementDetailService
	engagementDetailClients engagementDetailClients
	engagementDetailFiles   engagementDetailFiles
	clientDetail            clientDetailService
	clientFields            clientFieldService
	newEngagement           newEngagementCreateService
	newEngagementClients    newEngagementClientsService
	listViews               listViewService
	listViewPrefs           *listprefs.Service
	roleDetail              roleDetailService
	publicLimits            publicLimitService
}

// Option configures optional Handler dependencies.
type Option func(*Handler)

// WithLogger injects the request logging sink; defaults to slog.Default.
func WithLogger(logger *slog.Logger) Option {
	return func(h *Handler) { h.logger = logger }
}

func WithUseCaseExposure(allows func(string) bool) Option {
	return func(h *Handler) { h.exposure = allows }
}

func (h *Handler) useCaseExposed(id string) bool {
	return h.exposure == nil || h.exposure(id)
}

func WithRealtime(notifications, clients http.HandlerFunc) Option {
	return func(h *Handler) {
		h.notificationEvents = notifications
		h.clientEvents = clients
	}
}

// WithSetupToken sets the bootstrap setup-token requirement (hash only).
func WithSetupToken(token string) Option {
	return func(h *Handler) {
		if strings.TrimSpace(token) != "" {
			h.setupTokenHash = identity.SecretHash(token)
		}
	}
}

// WithOIDC enables OIDC provider listing for sign-in context.
func WithOIDC(registry *identity.OIDCRegistry) Option {
	return func(h *Handler) { h.oidc = registry }
}

// WithPasswordResetDelivery enables reset-email delivery for password-reset
// requests. Without it the request is still accepted generically, matching
// the legacy page when no mailer is configured.
func WithPasswordResetDelivery(mailer appmail.Sender, catalog *i18n.Catalog, publicURL string) Option {
	return func(h *Handler) {
		h.resetMailer = mailer
		h.resetCatalog = catalog
		h.resetPublicURL = publicURL
	}
}

// WithPresetInvitationDelivery enables managed-invitation email delivery for
// preset invitations. enabled reports whether a mailer is configured; when
// false the invitation link still returns with a delivery warning.
func WithPresetInvitationDelivery(mailer appmail.Sender, catalog *i18n.Catalog, publicURL string, enabled bool) Option {
	return func(h *Handler) {
		h.presetMailer = mailer
		h.presetCatalog = catalog
		h.presetPublicURL = publicURL
		h.presetDeliveryEnabled = enabled
	}
}

// WithMCPOAuth enables the OAuth authorize consent operations for the
// built-in MCP authorization server. Without it the operations stay
// unavailable (404), matching the legacy consent route registration.
func WithMCPOAuth(resourceURL string) Option {
	return func(h *Handler) { h.mcpResource = resourceURL }
}

// WithFiles enables the file copy operations backed by the files service.
// Without it the operations stay unavailable (404), matching the legacy
// page when no file service is composed.
func WithFiles(files fileCopyService) Option {
	return func(h *Handler) { h.files = files }
}

// WithInvitationDelivery enables workspace-invitation email delivery for
// the invitation administration operations. Without it invitations are still
// created and resent, matching the legacy page with no mailer configured.
func WithInvitationDelivery(mailer appmail.Sender, catalog *i18n.Catalog, publicURL string) Option {
	return func(h *Handler) {
		h.inviteMailer = mailer
		h.inviteCatalog = catalog
		h.invitePublicURL = publicURL
	}
}

// WithManagedConnections enables the managed-connections operations backed
// by the workspaceemail service. Without it the operations stay
// unavailable (404), matching the legacy page registration.
func WithManagedConnections(service managedConnectionService) Option {
	return func(h *Handler) { h.managedConnections = service }
}

// WithWebhooks enables the workspace webhook operations backed by the
// legacy webhook service. Without it the operations stay unavailable (404),
// matching the legacy page registration.
func WithWebhooks(service webhookService) Option {
	return func(h *Handler) { h.webhooks = service }
}

// WithWorkspaceEmail enables the workspace email settings operations backed
// by the workspaceemail service. Without it the operations stay unavailable
// (404), matching the legacy page registration.
func WithWorkspaceEmail(service workspaceEmailService) Option {
	return func(h *Handler) { h.workspaceEmail = service }
}

// WithReminderAuthority enables the reminder-authority operations backed by
// the clients-scheduling service. Without it the operations stay unavailable
// (404), matching the legacy page when no scheduling UI is configured.
func WithReminderAuthority(service reminderAuthorityService) Option {
	return func(h *Handler) { h.reminderAuthority = service }
}

// WithProvisioningPublicURL sets the public base used to build the SCIM
// endpoint URL. Without it the configured public origin is used.
func WithProvisioningPublicURL(publicURL string) Option {
	return func(h *Handler) { h.provisioningPublicURL = publicURL }
}

// WithCatalog enables the workspace catalog operations backed by the
// legacy catalog and currency services. Without it the operations stay
// unavailable (404), matching the legacy page registration.
func WithCatalog(catalog workspaceCatalogService, currencies workspaceCatalogCurrencies) Option {
	return func(h *Handler) {
		h.catalog = catalog
		h.catalogCurrencies = currencies
	}
}

// WithWorkspaceExport enables the workspace export operations backed by the
// portability service. Without it the operations stay unavailable (404),
// matching the legacy page when no exporter is composed.
func WithWorkspaceExport(service workspaceExportService) Option {
	return func(h *Handler) { h.workspaceExport = service }
}

// WithPaymentMethods enables the payment-methods operations backed by the
// transactions service. Without it the operations stay unavailable (404),
// matching the legacy page when no transactions service is composed.
func WithPaymentMethods(service paymentMethodService) Option {
	return func(h *Handler) { h.paymentMethods = service }
}

// WithTransactionSettings enables the transaction settings overview
// backed by the transactions service. Without it the operation stays
// unavailable (404), matching the legacy page when no transactions
// service is composed.
func WithTransactionSettings(service transactionSettingsService) Option {
	return func(h *Handler) { h.transactionSettings = service }
}
func New(auth *identity.Service, serviceCredential, publicOrigin string, opts ...Option) http.Handler {
	return newHandler(auth, nil, serviceCredential, publicOrigin, opts)
}

// NewWithEngagement enables the workspace-home read backed by the engagement service.
func NewWithEngagement(auth *identity.Service, eng *engagement.Service, serviceCredential, publicOrigin string, opts ...Option) http.Handler {
	return newHandler(auth, eng, serviceCredential, publicOrigin, opts)
}

func newHandler(auth *identity.Service, eng *engagement.Service, serviceCredential, publicOrigin string, opts []Option) http.Handler {
	h := &Handler{identity: auth, home: eng, secret: serviceCredential, origin: strings.TrimRight(publicOrigin, "/")}
	for _, opt := range opts {
		opt(h)
	}
	if h.logger == nil {
		h.logger = slog.Default()
	}
	mux := http.NewServeMux()
	if h.publicLimits != nil {
		mux.HandleFunc("POST "+prefix+"/public/limits/consume", h.consumePublicLimit)
	}
	mux.HandleFunc("GET "+prefix+"/session", h.session)
	mux.HandleFunc("GET "+prefix+"/shell-context", h.shellContext)
	mux.HandleFunc("POST "+prefix+"/workspaces", h.createWorkspace)
	mux.HandleFunc("GET "+prefix+"/setup", h.setupStatus)
	mux.HandleFunc("POST "+prefix+"/setup", h.createFirstOwner)
	mux.HandleFunc("GET "+prefix+"/auth/sign-in-context", h.signInContext)
	mux.HandleFunc("POST "+prefix+"/auth/sign-in", h.signIn)
	mux.HandleFunc("GET "+prefix+"/auth/oidc/{providerId}", h.oidcBegin)
	mux.HandleFunc("GET "+prefix+"/auth/mfa-context", h.mfaContext)
	mux.HandleFunc("POST "+prefix+"/auth/mfa/verify-totp", h.mfaVerifyTOTP)
	mux.HandleFunc("POST "+prefix+"/auth/mfa/verify-recovery", h.mfaVerifyRecovery)
	mux.HandleFunc("POST "+prefix+"/auth/mfa/verify-passkey", h.mfaVerifyPasskey)
	mux.HandleFunc("POST "+prefix+"/auth/mfa/cancel", h.mfaCancel)
	mux.HandleFunc("POST "+prefix+"/auth/password-reset", h.passwordResetRequest)
	mux.HandleFunc("POST "+prefix+"/auth/password-reset-token/check", h.passwordResetTokenCheck)
	mux.HandleFunc("POST "+prefix+"/auth/password-reset-token/complete", h.completePasswordReset)
	mux.HandleFunc("POST "+prefix+"/account/verify-email/check", h.emailVerificationTokenCheck)
	mux.HandleFunc("POST "+prefix+"/account/verify-email/complete", h.completeEmailVerification)
	mux.HandleFunc("POST "+prefix+"/invitations/proof/check", h.invitationProofCheck)
	mux.HandleFunc("POST "+prefix+"/invitations/proof/complete", h.invitationProofComplete)
	mux.HandleFunc("POST "+prefix+"/managed-invitations/start", h.managedInvitationStart)
	mux.HandleFunc("POST "+prefix+"/managed-invitations/proof/check", h.managedInvitationProofCheck)
	mux.HandleFunc("POST "+prefix+"/managed-invitations/proof/complete", h.managedInvitationProofComplete)
	mux.HandleFunc("POST "+prefix+"/managed-invitations/continue/check", h.managedContinuationCheck)
	mux.HandleFunc("POST "+prefix+"/managed-invitations/continue/accept", h.managedContinuationAccept)
	mux.HandleFunc("POST "+prefix+"/managed-invitations/continue/decline", h.managedContinuationDecline)
	mux.HandleFunc("POST "+prefix+"/invitations/landing/check", h.invitationLandingCheck)
	mux.HandleFunc("POST "+prefix+"/invitations/landing/register", h.invitationLandingRegister)
	mux.HandleFunc("POST "+prefix+"/invitations/continue/begin", h.invitationContinuationBegin)
	mux.HandleFunc("POST "+prefix+"/invitations/continue/check", h.invitationContinuationCheck)
	mux.HandleFunc("POST "+prefix+"/invitations/continue/accept", h.invitationContinuationAccept)
	mux.HandleFunc("POST "+prefix+"/intake/check", h.publicIntakeCheck)
	mux.HandleFunc("POST "+prefix+"/intake/submit", h.publicIntakeSubmit)
	if eng != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/home", h.workspaceHome)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/home/extras", h.workspaceHomeExtras)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/engagements/{engagementId}/intake-offering", h.engagementIntakeOffering)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/engagement-stages", h.engagementStagesContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/engagement-stages", h.createEngagementStage)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/engagement-stages/batch", h.createEngagementStageConfiguration)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/engagement-stages/label", h.setEngagementStageLabel)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/engagement-stages/{stageId}/rename", h.renameEngagementStage)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/engagement-stages/reorder", h.reorderEngagementStages)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/engagement-stages/{stageId}/archive", h.archiveEngagementStage)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/engagements/board", h.engagementBoardContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/engagements/board/move", h.moveEngagementBoardItem)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/engagements/actions", h.dueActionsContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/engagements/actions/{operation}", h.dueActionMutation)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/engagements/actions/{engagementId}/recovery", h.dueActionRecovery)
	}
	if h.files != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/files/export", h.filesExportPage)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/files/export/{fileId}/download", h.filesExportDownload)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/files", h.filesListContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/files", h.fileUpload)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/files/{fileId}", h.fileDetail)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/files/{fileId}/content", h.fileDownload)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/files/{fileId}/copy", h.fileCopyContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/files/{fileId}/copy", h.fileCopy)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/files/{fileId}/versions", h.fileVersionsContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/files/{fileId}/versions", h.fileVersionUpload)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/files/{fileId}/versions/{versionFileId}/content", h.fileVersionDownload)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/files/{fileId}/operation/cancel", h.fileVersionCancelUpload)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/files/{fileId}/operation/acknowledge", h.fileVersionAcknowledgeUpload)
	}
	if h.debts != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/debts", h.debtsContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/debts", h.createDebt)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/debts/movements", h.createDebtMovement)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/debts/{debtId}", h.debtDetail)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/debts/{debtId}/review", h.reviewDebtRepayment)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/debts/{debtId}/repayments", h.repayDebt)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/debts/{debtId}/installments", h.saveDebtInstallment)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/debts/{debtId}/installments/{installmentId}", h.saveDebtInstallment)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/debts/{debtId}/repayments/{repaymentId}/allocations", h.correctDebtAllocations)
	}
	if h.expectedExpenses != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/expected-expenses", h.expectedExpensesList)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/expected-expenses", h.createExpectedExpense)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/expected-expenses/{expectedExpenseId}", h.expectedExpenseDetail)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/expected-expenses/{expectedExpenseId}/convert", h.convertExpectedExpense)
	}
	if h.payables != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/payables", h.payablesList)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/payables", h.createPayable)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/payables/{payableId}", h.payableDetail)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/payables/{payableId}/payments", h.payPayable)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/payables/{payableId}/card-purchases", h.purchasePayableWithCard)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/payables/{payableId}/card-purchases/{purchaseId}/corrections", h.correctCardPayablePurchase)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/payables/{payableId}/card-purchases/{purchaseId}/credits", h.creditCardPurchase)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/payables/{payableId}/card-purchases/{purchaseId}/credits/preview", h.previewCardPurchaseCredit)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/payables/{payableId}/credits", h.creditPayable)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/payables/{payableId}/credits/{creditId}/corrections", h.correctPayableCredit)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/payables/{payableId}/payments/{paymentId}/corrections", h.correctPayablePayment)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/payables/{payableId}/corrections", h.correctPayable)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/payables/{payableId}/revisions/{revision}/correction-date", h.resolvePayableCorrectionDate)
	}
	if h.receivables != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/receivables", h.receivablesList)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/receivables", h.createReceivable)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/receivables/{receivableId}", h.receivableDetail)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/receivables/{receivableId}", h.correctReceivable)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/receivables/{receivableId}/revisions/{revision}/resolve-date", h.resolveReceivableCorrectionDate)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/receivables/{receivableId}/collection", h.collectionSchedule)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/receivables/{receivableId}/collection", h.scheduleCollection)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/provider-collections", h.providerCollections)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/provider-collections/{collectionId}/review", h.providerCollectionReview)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/provider-collections/{collectionId}/refunds", h.providerRefunds)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/provider-collections/{collectionId}/refunds", h.recordProviderRefund)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/provider-collections/{collectionId}/refunds/validate-amount", h.validateProviderRefundAmount)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/provider-collections/{collectionId}/attestation", h.attestStripeCollection)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/provider-settlements", h.settleProviderCollections)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/provider-settlements/preview", h.previewProviderSettlement)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/provider-settlements/{settlementId}", h.providerSettlement)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/receivables/{receivableId}/provider-collections", h.providerCollections)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/receivables/{receivableId}/provider-collections", h.identifyProviderCollection)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/receivables/{receivableId}/receipts", h.receiptsContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/receivables/{receivableId}/receipts", h.recordReceipt)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/receivables/{receivableId}/receipts/{receiptId}/corrections", h.correctReceipt)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/receivables/{receivableId}/reminder/reconcile", h.reconcileReceivableReminder)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/receivable-reminders", h.clientReceivableReminders)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/receivable-reminders", h.receivableReminderSettings)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/receivable-reminders", h.saveReceivableReminderSettings)
	}
	if h.financePosition != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/position", h.financePositionReport)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/closing", h.financeClosingReport)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/obligations", h.financeObligationsReport)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/comparison", h.financeComparisonReport)
	}
	if h.financeCards != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/cards", h.financeCardsContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/cards", h.createFinanceCard)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/cards/{cardId}", h.financeCardDetail)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/cards/{cardId}/corrections", h.correctFinanceCard)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/cards/{cardId}/corrections/preview", h.previewFinanceCardCorrection)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/cards/{cardId}/payments", h.payFinanceCard)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/cards/{cardId}/payments/preview", h.previewFinanceCardPayment)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/cards/{cardId}/statements", h.confirmFinanceCardStatement)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/cards/{cardId}/statements/preview", h.previewFinanceCardStatement)
	}
	if h.financeAccounts != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/accounts", h.financeAccountsContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/accounts", h.createFinanceAccount)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/accounts/{accountId}", h.financeAccountDetail)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/accounts/{accountId}", h.updateFinanceAccount)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/accounts/{accountId}/transfers", h.createFinanceTransfer)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/accounts/{accountId}/transfers/{transferId}/corrections", h.correctFinanceTransfer)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/accounts/{accountId}/movements", h.createFinanceMovement)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/accounts/{accountId}/movements/{movementId}/corrections", h.correctFinanceMovement)
	}
	if h.financeStripe != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/stripe", h.stripeContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/stripe", h.stripeConnect)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/stripe/disconnect", h.stripeDisconnect)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/stripe/reviews/{reviewId}/reconcile", h.stripeReconcile)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/stripe/reviews/{reviewId}/match", h.stripeMatchReview)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/stripe/review-evidence", h.stripeReviewEvidence)
	}
	if h.suppliers != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/suppliers", h.suppliersContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/suppliers", h.createSupplier)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/suppliers/{supplierId}", h.supplierDetail)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/suppliers/{supplierId}", h.updateSupplier)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/finance/suppliers/{supplierId}/clients", h.linkSupplierClient)
	}
	if h.inventory != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/stock", h.inventoryStock)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/stock/enable", h.inventoryEnable)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/stock/adjustments", h.inventoryAdjust)
		if _, ok := h.inventory.(inventoryConsumptionService); ok {
			mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/stock/consumptions", h.consumptionHistory)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/stock/consumptions", h.consumptionMutation)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/stock/consumptions/preview", h.consumptionMutation)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/stock/consumptions/{consumptionId}/corrections", h.consumptionMutation)
		}
		if _, ok := h.inventory.(inventorySaleService); ok {
			mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/sales", h.inventorySaleHistory)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/sales", h.createInventorySale)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/sales/{saleId}/corrections", h.correctInventorySale)
			if _, ok := h.inventory.(inventorySalePreviewService); ok {
				mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/sales/preview", h.previewInventorySale)
			}
		}
		if _, ok := h.inventory.(inventoryCostService); ok {
			mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/stock/cost-lots", h.inventoryCostLots)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/stock/cost-lots", h.recordInventoryCostLot)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/stock/cost-lots/{lotId}/corrections", h.correctInventoryCostLot)
		}
	}
	if h.financeReports != nil || h.inventoryReports != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/reports/{report}", h.financeReport)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/finance/reports/{report}/export", h.financeReportExport)
	}
	if h.purchases != nil {
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/purchases", h.createInventoryPurchase)
	}
	if h.catalog != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/catalog/context", h.workspaceCatalog)
		if h.exposure == nil {
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/catalog", h.createCatalogEntry)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/edit", h.updateCatalogEntry)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/archive", h.archiveCatalogEntry)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/delete", h.deleteCatalogEntry)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/prices", h.addCatalogPrice)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/prices/{priceId}/edit", h.updateCatalogPrice)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/catalog/{entryId}/prices/{priceId}/delete", h.deleteCatalogPrice)
		}
	}
	if h.newClient != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/clients/new", h.newClientContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/clients/new", h.createNewClient)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/clients/result", h.clientWriteResultContext)
	}
	if h.newEngagement != nil && h.newEngagementClients != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/engagements/new", h.newEngagementContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/engagements/new", h.createNewEngagement)
	}
	mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings", h.workspaceSettingsLanding)
	if h.intake != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/authorities/intake-email", h.workspaceIntakeEmailAuthority)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/authorities/intake-email/save", h.saveIntakeEmailAuthority)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/authorities/intake-email/clear", h.clearIntakeEmailAuthority)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/authorities/intake-email/retry", h.retryIntakeEmailDeliveries)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/intake", h.workspaceIntakeSettings)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/intake/{action}", h.intakeSettingsMutation)
	}
	if h.webhooks != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/webhooks/{webhookId}/deliveries", h.webhookDeliveries)
	}
	mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/general", h.workspaceGeneralSettings)
	if h.workspaceEmail != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/email", h.workspaceEmailSettings)
		mux.HandleFunc("PATCH "+prefix+"/workspaces/{workspaceId}/settings/email", h.updateWorkspaceEmailSettings)
		mux.HandleFunc("PATCH "+prefix+"/workspaces/{workspaceId}/settings/email/operational-approval", h.updateWorkspaceEmailOperationalApproval)
	}
	if h.ai != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/ai", h.workspaceAISettings)
		mux.HandleFunc("PATCH "+prefix+"/workspaces/{workspaceId}/settings/ai", h.updateWorkspaceAISettings)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ai/enable", h.enableWorkspaceAISettings)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ai/disable", h.disableWorkspaceAISettings)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/ai/skills", h.workspaceAISkills)
		mux.HandleFunc("PATCH "+prefix+"/workspaces/{workspaceId}/settings/ai/skills", h.updateWorkspaceAISkills)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/ai/exceptions", h.workspaceAIExceptions)
		mux.HandleFunc("PATCH "+prefix+"/workspaces/{workspaceId}/settings/ai/exceptions", h.updateWorkspaceAIExceptions)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/ai/provider-privacy", h.workspaceAIProviderPrivacy)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ai/provider-privacy", h.workspaceAIProviderPrivacy)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/ai/providers", h.workspaceAIProviders)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ai/providers", h.saveWorkspaceAIProvider)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ai/providers/{connectionId}/delete", h.deleteWorkspaceAIProvider)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/ai/models", h.workspaceAIModels)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ai/models/default", h.setWorkspaceAIModelDefault)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ai/models/enabled", h.setWorkspaceAIModelEnabled)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ai/models/delete", h.deleteWorkspaceAIModel)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/ai/catalog", h.workspaceAICatalog)
	}
	if h.aiCatalog != nil {
		mux.HandleFunc("POST "+prefix+"/internal/ai/catalog/{action}", h.operatorAICatalog)
	}
	if h.assistant != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/assistant", h.assistantContext)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/assistant/preferences", h.assistantPreferences)
		mux.HandleFunc("PATCH "+prefix+"/workspaces/{workspaceId}/assistant/preferences", h.saveAssistantPreferences)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/assistant/conversations", h.assistantConversations)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/assistant/conversations", h.createAssistantConversation)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/assistant/references/resolve", h.resolveAssistantReferences)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/assistant/conversations/{conversationId}", h.assistantConversation)
		mux.HandleFunc("PATCH "+prefix+"/workspaces/{workspaceId}/assistant/conversations/{conversationId}", h.renameAssistantConversation)
		mux.HandleFunc("DELETE "+prefix+"/workspaces/{workspaceId}/assistant/conversations/{conversationId}", h.deleteAssistantConversation)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/assistant/conversations/{conversationId}/messages", h.sendAssistantMessage)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/assistant/conversations/{conversationId}/model", h.setAssistantConversationModel)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/assistant/conversations/{conversationId}/mode", h.setAssistantConversationMode)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/assistant/conversations/{conversationId}/stop", h.stopAssistantRun)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/assistant/conversations/{conversationId}/resume", h.resumeAssistantRun)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/assistant/conversations/{conversationId}/stream", h.streamAssistantConversation)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/assistant/conversations/{conversationId}/tools/{callId}", h.assistantToolDetail)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/assistant/conversations/{conversationId}/approvals", h.assistantApprovals)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/assistant/conversations/{conversationId}/approvals/{approvalId}/decision", h.decideAssistantApproval)
		mux.HandleFunc("POST "+prefix+"/worker/runs/{runId}/context", h.workerRunContext)
		mux.HandleFunc("POST "+prefix+"/worker/runs/{runId}/provider-config", h.workerProviderConfig)
		mux.HandleFunc("POST "+prefix+"/worker/runs/{runId}/budget/reserve", h.workerBudgetReserve)
		mux.HandleFunc("POST "+prefix+"/worker/runs/{runId}/budget/settle", h.workerBudgetSettle)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/assistant/budget/reconcile", h.reconcileAssistantBudget)
		mux.HandleFunc("POST "+prefix+"/worker/runs/{runId}/renew", h.workerRenew)
		mux.HandleFunc("POST "+prefix+"/worker/runs/{runId}/events", h.workerAppendText)
		mux.HandleFunc("POST "+prefix+"/worker/runs/{runId}/thinking", h.workerAppendThinking)
		mux.HandleFunc("POST "+prefix+"/worker/runs/{runId}/thinking/complete", h.workerCompleteThinking)
		mux.HandleFunc("POST "+prefix+"/worker/runs/{runId}/provider-state", h.workerSaveProviderState)
		mux.HandleFunc("POST "+prefix+"/worker/runs/{runId}/complete", h.workerComplete)
		mux.HandleFunc("POST "+prefix+"/worker/runs/{runId}/fail", h.workerFail)
		mux.HandleFunc("POST "+prefix+"/worker/runs/{runId}/operations", h.workerOperation)
		mux.HandleFunc("POST "+prefix+"/worker/runs/{runId}/tools/begin", h.workerToolBegin)
		mux.HandleFunc("POST "+prefix+"/worker/runs/{runId}/tools/execute", h.workerToolExecute)
	}
	mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/invitations", h.workspaceInvitations)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/invitations/create", h.createWorkspaceInvitation)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/invitations/check", h.checkWorkspaceInvitation)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/invitations/resend", h.resendWorkspaceInvitation)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/invitations/revoke", h.revokeWorkspaceInvitation)
	mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/tokens", h.workspaceAPITokens)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/tokens/create", h.createWorkspaceAPIToken)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/tokens/revoke", h.revokeWorkspaceAPIToken)
	if h.webhooks != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/webhooks", h.workspaceWebhooks)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/webhooks/create", h.createWebhook)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/webhooks/{webhookId}/rotate", h.rotateWebhookSecret)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/webhooks/{webhookId}/delete", h.deleteWebhook)
	}
	if h.workspaceExport != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/export", h.workspaceExportSettings)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/export/download", h.workspaceExportDownload)
	}
	if h.paymentMethods != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/transactions/payment-methods", h.workspacePaymentMethods)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/transactions/payment-methods", h.saveWorkspacePaymentMethod)
	}
	if h.paymentMethods != nil {
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/transactions/payment-methods/check", h.checkWorkspacePaymentMethod)
	}
	if h.transactions != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/transactions", h.transactionsListContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/transactions", h.createTransaction)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/transactions/{entryId}/void", h.voidTransaction)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/transactions/{entryId}/update-field", h.updateTransactionField)
	}
	if h.schedulingResources != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/scheduling", h.schedulingContext)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/scheduling/context", h.schedulingContext)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/scheduling/clients/{clientId}/bookings", h.clientBookings)
		if h.exposure == nil {
			mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/scheduling/next-booking", h.schedulingNextBooking)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/scheduling", h.createSchedulingResource)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/scheduling/time-zone", h.updateSchedulingTimeZone)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/scheduling/{resourceId}/edit", h.updateSchedulingResource)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/scheduling/{resourceId}/working-hours", h.updateSchedulingHours)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/scheduling/{resourceId}/bookings", h.bookScheduling)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/scheduling/{resourceId}/bookings/{bookingId}/move", h.moveSchedulingBooking)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/scheduling/{resourceId}/bookings/{bookingId}/status", h.setSchedulingBookingStatus)
			mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/scheduling/bookings/{bookingId}/engagement", h.setSchedulingBookingEngagement)
		}
	}
	if h.groupScheduling != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/scheduling/{resourceId}/group-sessions", h.groupSchedule)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/scheduling/{resourceId}/group-sessions", h.createGroupSession)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/capacity", h.setGroupCapacity)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/roster", h.groupRoster)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/check-in/resolve", h.resolveGroupCheckin)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/check-in/confirm", h.confirmGroupCheckin)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/courtesy", h.clientCourtesyStatus)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/attendance-history", h.clientAttendanceHistory)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/reservations", h.reserveGroupSession)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/reservations/{reservationId}/cancel", h.cancelGroupReservation)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/reservations/{reservationId}/move", h.moveGroupReservation)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/move-review", h.previewGroupSessionMove)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/move", h.moveGroupSession)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/reservations/{reservationId}/attendance", h.recordGroupAttendance)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/reservations/{reservationId}/attendance/corrections", h.correctGroupAttendance)
		mux.HandleFunc("GET "+prefix+"/customer/workspaces", h.customerWorkspaces)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/customer/bookings", h.customerGroupBookings)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/customer/courtesy", h.customerCourtesy)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/customer/bookings/{bookingId}/reservations", h.customerReserveGroupSession)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/customer/bookings/{bookingId}/reservations/{reservationId}/cancel", h.customerCancelGroupReservation)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/customer/bookings/{bookingId}/reservations/{reservationId}/move", h.customerMoveGroupReservation)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/customer/bookings/{bookingId}/reservations/{reservationId}/check-in-code", h.customerCheckinCode)
	}
	if h.clientsList != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/clients", h.clientsListContext)
	}
	if h.engagementsList != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/engagements", h.engagementsListContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/engagements/bulk-move", h.bulkMoveEngagements)
	}
	if h.engagementDetail != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/engagements/{engagementId}/detail", h.engagementDetailContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/engagements/{engagementId}/detail/name", h.setEngagementDetailName)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/engagements/{engagementId}/detail/notes", h.setEngagementDetailNotes)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/engagements/{engagementId}/detail/stage", h.moveEngagementDetail)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/engagements/{engagementId}/detail/next-action", h.setEngagementDetailNextAction)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/engagements/{engagementId}/detail/quote", h.setEngagementDetailQuote)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/engagements/{engagementId}/detail/agreement", h.setEngagementDetailAgreement)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/engagements/{engagementId}/detail/assignee", h.setEngagementDetailAssignee)
	}
	if h.followUps != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/follow-ups", h.followUpContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/follow-ups", h.scheduleFollowUp)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/follow-ups/{followUpId}/cancel", h.cancelFollowUp)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/client-followups", h.clientFollowUpSettings)
		mux.HandleFunc("PATCH "+prefix+"/workspaces/{workspaceId}/settings/client-followups", h.updateClientFollowUpSettings)
	}
	if h.clientDetail != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/customer-grant", h.customerGrantStatus)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/customer-grant/{action}", h.customerGrantAction)
		mux.HandleFunc("POST "+prefix+"/customer-grants/{action}", h.customerGrantCustomerAction)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/review-cases", h.reviewCasesList)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/review-cases", h.reviewCaseCreate)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/review-cases/{caseId}", h.reviewCaseGet)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/review-cases/{caseId}/resolve", h.reviewCaseResolve)
		mux.HandleFunc("POST "+prefix+"/public/client-email-verification/{workspaceId}", h.completeClientEmailVerification)
		mux.HandleFunc("POST "+prefix+"/public/promotional-withdrawal", h.withdrawPromotionalPermission)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/email-verification", h.clientEmailVerificationStatus)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/email-verification/{action}", h.clientEmailVerificationAction)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/detail", h.clientDetailContext)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/communication-preferences", h.communicationPreferences)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/communication-preferences", h.recordCommunicationPreference)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/communication-dispatches", h.communicationDispatches)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/outbound-messages", h.outboundMessages)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/outbound-messages/compose", h.outboundMessageCompose)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/outbound-messages", h.sendOutboundMessage)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/outbound-messages/{messageId}/reconcile", h.reconcileOutboundMessage)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/detail", h.updateClientDetail)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/detail/field", h.updateClientField)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/detail/values/{fieldId}", h.setClientValueDetail)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/detail/values/{fieldId}/clear", h.clearClientValueDetail)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/detail/timeline", h.addClientTimelineEntryDetail)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/detail/onboarding", h.addClientOnboarding)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/detail/archive", h.archiveClientDetail)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/clients/{clientId}/detail/unarchive", h.unarchiveClientDetail)
	}
	if h.listViews != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/lists/{list}/views", h.listViewsList)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/lists/{list}/views", h.createListViewUI)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/lists/{list}/views/columns", h.setListViewColumns)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/lists/{list}/views/{viewId}/update", h.updateListViewUI)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/lists/{list}/views/{viewId}/apply", h.applyListViewUI)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/lists/{list}/views/{viewId}/rename", h.renameListViewUI)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/lists/{list}/views/{viewId}/delete", h.deleteListViewUI)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/lists/{list}/views/{viewId}/default", h.setListViewDefaultUI)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/lists/{list}/views/clear/default", h.setListViewDefaultUI)
	}
	if h.roleDetail != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/roles/{roleId}/detail", h.getRoleDetail)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/roles/{roleId}/detail/preview", h.previewRoleDetail)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/roles/{roleId}/detail/apply", h.applyRoleDetail)
	}
	mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/audit", h.workspaceAuditHistory)
	mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/roles", h.workspaceRolesList)
	if h.transactionSettings != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/transactions", h.workspaceTransactionSettings)
	}
	if h.expenseCategories != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/transactions/categories", h.expenseCategoriesContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/transactions/categories", h.createExpenseCategory)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/transactions/categories/{categoryId}/rename", h.renameExpenseCategory)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/transactions/categories/{categoryId}/archive", h.archiveExpenseCategory)
	}
	if h.expenseCategories != nil {
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/transactions/categories/check", h.checkExpenseCategory)
	}
	if h.clientFields != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/client-fields", h.clientFieldsContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/client-fields", h.createClientField)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/client-fields/batch", h.createClientFieldBatch)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/client-fields/{fieldId}/archive", h.archiveClientField)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/client-fields/{fieldId}/restore", h.restoreClientField)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/client-fields/{fieldId}/delete", h.deleteClientField)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/client-fields/{fieldId}/options", h.createClientFieldOption)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/client-fields/{fieldId}/options/{optionId}/delete", h.deleteClientFieldOption)
	}
	if h.currencySettings != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/currencies", h.workspaceCurrencySettings)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/currencies", h.saveWorkspaceCurrencySettings)
	}
	mux.HandleFunc("PATCH "+prefix+"/workspaces/{workspaceId}/settings/general", h.updateWorkspaceGeneralSettings)
	mux.HandleFunc("PATCH "+prefix+"/workspaces/{workspaceId}/settings/general/notification-preferences", h.updateWorkspaceGeneralNotificationPreference)
	mux.HandleFunc("PATCH "+prefix+"/workspaces/{workspaceId}/settings/general/terminology", h.updateWorkspaceGeneralTerminology)
	if h.reminderAuthority != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/reminder-authority", h.workspaceReminderAuthority)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/reminder-authority", h.updateReminderAuthority)
	}
	mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/members", h.workspaceMembers)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/members/role", h.changeMemberRole)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/members/remove", h.removeMember)
	mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/member-tokens", h.workspaceMemberTokens)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/member-tokens/create", h.createWorkspaceMemberToken)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/member-tokens/update", h.updateWorkspaceMemberToken)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/member-tokens/revoke", h.revokeWorkspaceMemberToken)
	mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/provisioning", h.workspaceProvisioning)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/provisioning/create", h.createProvisioningCredential)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/provisioning/revoke", h.revokeProvisioningCredential)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/provisioning/default-role", h.setProvisioningDefaultRole)
	mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/managed-workspaces/presets/apply/{targetId}", h.presetApplyContext)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/managed-workspaces/presets/apply/{targetId}/preview", h.presetApplyPreview)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/managed-workspaces/presets/apply/{targetId}/apply", h.presetApply)
	mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/grants", h.managedGrantsContext)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/grants/preview", h.managedGrantsPreview)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/grants/apply", h.managedGrantsApply)
	mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/limits", h.managedLimits)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/limits", h.saveManagedLimits)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/limits/preview", h.managedLimitsPreview)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/limits/apply", h.managedLimitsApply)
	mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/connections", h.managedConnectionsContext)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/connections/apply", h.managedConnectionApply)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/connections/remove", h.managedConnectionRemove)
	mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/deletion", h.workspaceDeletionPreview)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/deletion/delete", h.deleteWorkspace)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/deletion/schedule", h.scheduleWorkspaceDeletion)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/deletion/cancel", h.cancelWorkspaceDeletion)
	mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/ownership", h.ownershipContext)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ownership/propose", h.proposeOwnership)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ownership/accept", h.acceptOwnership)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ownership/cancel", h.cancelOwnership)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ownership/leave", h.leaveWorkspace)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ownership/oidc-begin", h.ownershipOIDCBegin)
	mux.HandleFunc("POST "+prefix+"/auth/oidc-ownership-callback", h.ownershipOIDCCallback)
	mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/managed-workspaces", h.managedWorkspacesOverview)
	mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/managed-workspaces/presets", h.managementPresets)
	mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/managed-workspaces/preset-invitations", h.presetInvitationContext)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/managed-workspaces/preset-invitations/review", h.reviewPresetInvitation)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/managed-workspaces/preset-invitations/send", h.sendPresetInvitation)
	mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/features", h.managedFeatures)
	mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/features", h.setManagedFeature)
	mux.HandleFunc("PATCH "+prefix+"/account/locale", h.locale)
	mux.HandleFunc("GET "+prefix+"/account", h.accountContext)
	mux.HandleFunc("PATCH "+prefix+"/account", h.accountProfile)
	mux.HandleFunc("PATCH "+prefix+"/account/notification-preferences", h.accountNotificationPreference)
	mux.HandleFunc("GET "+prefix+"/account/security", h.securityContext)
	mux.HandleFunc("POST "+prefix+"/account/security/totp/start", h.securityTOTPStart)
	mux.HandleFunc("POST "+prefix+"/account/security/totp/complete", h.securityTOTPComplete)
	mux.HandleFunc("POST "+prefix+"/account/security/totp/remove", h.securityTOTPRemove)
	mux.HandleFunc("POST "+prefix+"/account/security/passkey/start", h.securityPasskeyStart)
	mux.HandleFunc("POST "+prefix+"/account/security/passkey/complete", h.securityPasskeyComplete)
	mux.HandleFunc("POST "+prefix+"/account/security/passkey/remove", h.securityPasskeyRemove)
	mux.HandleFunc("POST "+prefix+"/auth/oidc-callback", h.oidcCallback)
	mux.HandleFunc("GET "+prefix+"/account/sessions", h.accountSessions)
	mux.HandleFunc("POST "+prefix+"/account/sessions/{sessionId}/revoke", h.accountSessionRevoke)
	mux.HandleFunc("GET "+prefix+"/admin/workspace-allowances", h.workspaceAllowances)
	mux.HandleFunc("PUT "+prefix+"/admin/workspace-allowances/{userId}", h.setWorkspaceAllowance)
	mux.HandleFunc("POST "+prefix+"/admin/workspace-allowances/attest", h.attestWorkspaceCreator)
	mux.HandleFunc("GET "+prefix+"/workspaces/recoverable", h.recoverableWorkspaces)
	mux.HandleFunc("POST "+prefix+"/workspaces/recoverable/{workspaceId}/restore", h.restoreRecoverableWorkspace)
	mux.HandleFunc("GET "+prefix+"/oauth/authorize", h.oauthAuthorizeContext)
	mux.HandleFunc("POST "+prefix+"/oauth/authorize", h.oauthAuthorizeDecision)
	mux.HandleFunc("GET "+prefix+"/notifications", h.listNotifications)
	mux.HandleFunc("POST "+prefix+"/notifications/{notificationId}/read", h.markNotificationRead)
	if h.notificationEvents != nil {
		mux.HandleFunc("GET "+prefix+"/notifications/events", h.notificationEvents)
	}
	if h.clientEvents != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/clients/events", h.clientEvents)
	}
	mux.HandleFunc(prefix+"/", func(w http.ResponseWriter, r *http.Request) {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
	})
	return h.middleware(mux)
}

func (h *Handler) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := r.Header.Get("X-Request-ID")
		if !validRequestID(requestID) {
			requestID = newRequestID()
		}
		w.Header().Set("X-Request-ID", requestID)
		w.Header().Set("Cache-Control", "private, no-store")
		workerRoute := strings.HasPrefix(r.URL.Path, prefix+"/worker/")
		if workerRoute {
			if h.workerSecret == "" || !bearerMatches(r.Header.Get("Authorization"), h.workerSecret) {
				writeProblem(w, http.StatusUnauthorized, "worker-authentication-required", "The worker service credential is invalid.", requestID)
				return
			}
		} else {
			if h.secret == "" || !bearerMatches(r.Header.Get("Authorization"), h.secret) {
				writeProblem(w, http.StatusUnauthorized, "service-authentication-required", "The service credential is invalid.", requestID)
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
				if h.origin == "" || r.Header.Get("Origin") != h.origin {
					writeProblem(w, http.StatusForbidden, "origin-forbidden", "The request origin is not allowed.", requestID)
					return
				}
			}
		}
		next.ServeHTTP(w, contextWithRequestID(r, requestID))
	})
}

func (h *Handler) session(w http.ResponseWriter, r *http.Request) {
	secret, ok := sessionSecret(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "session-required", "A valid session is required.", requestID(r))
		return
	}
	session, err := h.identity.AuthenticateSession(r.Context(), secret)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, struct {
		UserID    identity.UserID `json:"userId"`
		SessionID string          `json:"sessionId"`
		ExpiresAt time.Time       `json:"expiresAt"`
	}{session.UserID, session.ID, session.ExpiresAt})
}

type shellWorkspace struct {
	ID          int64         `json:"id"`
	Name        string        `json:"name"`
	Role        identity.Role `json:"role"`
	Locale      string        `json:"locale"`
	Permissions []string      `json:"permissions"`
	Features    []string      `json:"features"`
}

// shellContext is the Go-owned read the authenticated shell needs: profile,
// accessible workspaces with live permission facts, and the current workspace
// (requested member workspace, else the user's default). No claims are issued;
// every permission list is recomputed from current membership on this request.
func (h *Handler) shellContext(w http.ResponseWriter, r *http.Request) {
	secret, ok := sessionSecret(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "session-required", "A valid session is required.", requestID(r))
		return
	}
	ctx := r.Context()
	started := time.Now()
	var sessionElapsed, workspacesElapsed, featuresElapsed, allowanceElapsed time.Duration
	defer func() {
		h.logSlowRequestPhases(ctx, requestID(r), "shell-context", []requestPhase{
			{"session", sessionElapsed},
			{"workspaces", workspacesElapsed},
			{"features", featuresElapsed},
			{"allowance", allowanceElapsed},
			{"total", time.Since(started)},
		})
	}()
	sessionStarted := time.Now()
	session, err := h.identity.AuthenticateSession(ctx, secret)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return
	}
	profile, err := h.identity.GetUserProfile(ctx, session.UserID)
	sessionElapsed = time.Since(sessionStarted)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return
	}
	workspacesStarted := time.Now()
	summaries, defaultID, hasDefault, err := h.identity.ListWorkspacesWithDefault(ctx, session.UserID)
	workspacesElapsed = time.Since(workspacesStarted)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "shell-context-failed", "Unable to load shell context.", requestID(r))
		return
	}
	featuresStarted := time.Now()
	installed, err := h.identity.InstalledManagedFeatures(ctx)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "shell-context-failed", "Unable to load shell context.", requestID(r))
		return
	}
	workspaces := make([]shellWorkspace, 0, len(summaries))
	for _, summary := range summaries {
		principal, err := h.identity.Authorize(ctx, session.UserID, summary.ID, identity.WorkspaceRead)
		if err != nil {
			continue
		}
		permissions := make([]string, 0, len(principal.Permissions))
		for permission, allowed := range principal.Permissions {
			if allowed {
				permissions = append(permissions, string(permission))
			}
		}
		slices.Sort(permissions)
		features := make([]string, 0, len(installed)+1)
		if h.ai != nil {
			features = append(features, "ai")
		}
		if len(installed) > 0 {
			available, err := h.identity.FeaturesAvailable(ctx, summary.ID, installed)
			if err != nil {
				writeProblem(w, http.StatusInternalServerError, "shell-context-failed", "Unable to load shell context.", requestID(r))
				return
			}
			for _, feature := range installed {
				if available[feature] {
					features = append(features, feature)
				}
			}
		}
		workspaces = append(workspaces, shellWorkspace{int64(summary.ID), summary.Name, summary.Role, summary.Locale, permissions, features})
	}
	featuresElapsed = time.Since(featuresStarted)
	var currentID *int64
	if raw := r.URL.Query().Get("workspaceId"); raw != "" {
		requested, parseErr := strconv.ParseInt(raw, 10, 64)
		if parseErr != nil {
			writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
			return
		}
		found := false
		for _, workspace := range workspaces {
			if int64(workspace.ID) == requested {
				id := workspace.ID
				currentID = &id
				found = true
			}
		}
		if !found {
			writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
			return
		}
	} else if hasDefault {
		for _, workspace := range workspaces {
			if workspace.ID == int64(defaultID) {
				id := workspace.ID
				currentID = &id
			}
		}
	}
	if currentID == nil && len(workspaces) > 0 {
		id := workspaces[0].ID
		currentID = &id
	}
	allowanceStarted := time.Now()
	canCreateWorkspace, err := h.identity.WorkspaceCreationAvailable(ctx, session.UserID, session.AuthLevel)
	allowanceElapsed = time.Since(allowanceStarted)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "shell-context-failed", "Unable to load shell context.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, struct {
		User                  profileJSON      `json:"user"`
		SessionID             string           `json:"sessionId"`
		ExpiresAt             time.Time        `json:"expiresAt"`
		Workspaces            []shellWorkspace `json:"workspaces"`
		CurrentWorkspace      *shellWorkspace  `json:"currentWorkspace"`
		CurrentWorkspaceID    *int64           `json:"currentWorkspaceId"`
		CanCreateWorkspace    bool             `json:"canCreateWorkspace"`
		MultiWorkspaceEnabled bool             `json:"multiWorkspaceEnabled"`
	}{
		User:      profileJSON{ID: int64(session.UserID), Email: profile.Email, DisplayName: profile.DisplayName, Locale: profile.Locale, Timezone: profile.Timezone, Theme: profile.Theme},
		SessionID: session.ID, ExpiresAt: session.ExpiresAt, Workspaces: workspaces,
		CurrentWorkspace: currentOf(workspaces, currentID), CurrentWorkspaceID: currentID, CanCreateWorkspace: canCreateWorkspace,
		MultiWorkspaceEnabled: h.identity.WorkspaceCreationEnabled(),
	})
}

// createWorkspace creates a workspace owned by the session user through the
// existing identity service. Session + CSRF required (middleware enforces the
// service credential and exact origin); every creation gate (single-workspace
// mode, MFA, creator allowance) is rechecked by the service transaction.
func (h *Handler) createWorkspace(w http.ResponseWriter, r *http.Request) {
	secret, ok := sessionSecret(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "session-required", "A valid session is required.", requestID(r))
		return
	}
	ctx := r.Context()
	session, err := h.identity.AuthenticateSession(ctx, secret)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return
	}
	csrf := r.Header.Get("X-CSRF-Token")
	if csrf == "" || !h.identity.VerifyCSRF(ctx, session.ID, csrf) {
		writeProblem(w, http.StatusForbidden, "csrf-invalid", "A valid CSRF token is required.", requestID(r))
		return
	}
	var input struct {
		Name   string `json:"name"`
		Locale string `json:"locale"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	principal := identity.Principal{UserID: session.UserID, AuthMethod: session.AuthMethod, AuthLevel: session.AuthLevel}
	workspaceID, err := h.identity.CreateWorkspace(ctx, principal, identity.WorkspaceCreateInput{Name: input.Name, Locale: input.Locale},
		identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		switch {
		case errors.Is(err, identity.ErrInvalidWorkspaceName), errors.Is(err, identity.ErrInvalidLocale):
			writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace details are invalid.", requestID(r))
		case errors.Is(err, identity.ErrWorkspaceCreatorAllowance):
			writeProblem(w, http.StatusConflict, "workspace-creation-limit", "You have reached your workspace creation limit.", requestID(r))
		case errors.Is(err, identity.ErrWorkspaceCreatorUnknown):
			writeProblem(w, http.StatusConflict, "workspace-creation-unavailable", "Workspace creation is temporarily unavailable.", requestID(r))
		case errors.Is(err, identity.ErrWorkspaceCreationDisabled):
			writeProblem(w, http.StatusForbidden, "workspace-creation-disabled", "Workspace creation is not available.", requestID(r))
		case errors.Is(err, identity.ErrMFARequired):
			writeProblem(w, http.StatusForbidden, "mfa-required", "Multi-factor authentication is required.", requestID(r))
		case errors.Is(err, identity.ErrForbidden):
			writeProblem(w, http.StatusForbidden, "workspace-creation-forbidden", "Workspace creation is not available.", requestID(r))
		default:
			writeProblem(w, http.StatusInternalServerError, "workspace-creation-failed", "Unable to create the workspace.", requestID(r))
		}
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		WorkspaceID int64 `json:"workspaceId"`
	}{int64(workspaceID)})
}

type profileJSON struct {
	ID          int64  `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	Locale      string `json:"locale"`
	Timezone    string `json:"timezone"`
	Theme       string `json:"theme"`
}

func currentOf(workspaces []shellWorkspace, id *int64) *shellWorkspace {
	if id == nil {
		return nil
	}
	for i := range workspaces {
		if workspaces[i].ID == *id {
			return &workspaces[i]
		}
	}
	return nil
}

func (h *Handler) locale(w http.ResponseWriter, r *http.Request) {
	secret, ok := sessionSecret(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "session-required", "A valid session is required.", requestID(r))
		return
	}
	session, err := h.identity.AuthenticateSession(r.Context(), secret)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return
	}
	csrf := r.Header.Get("X-CSRF-Token")
	if csrf == "" || !h.identity.VerifyCSRF(r.Context(), session.ID, csrf) {
		writeProblem(w, http.StatusForbidden, "csrf-invalid", "A valid CSRF token is required.", requestID(r))
		return
	}
	var input struct {
		Locale string `json:"locale"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	if err := h.identity.SetUserLocale(r.Context(), session.UserID, input.Locale, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-locale", "The locale is invalid.", requestID(r))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type homeActionJSON struct {
	ClientID       string `json:"clientId"`
	ClientName     string `json:"clientName"`
	EngagementID   string `json:"engagementId"`
	EngagementName string `json:"engagementName"`
	Text           string `json:"text"`
	DueDate        string `json:"dueDate"`
	Overdue        bool   `json:"overdue"`
}

type homeStageJSON struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count *int   `json:"count"`
}

type homeActivityJSON struct {
	Kind           string  `json:"kind"`
	ClientID       *string `json:"clientId"`
	ClientName     string  `json:"clientName"`
	EngagementID   *string `json:"engagementId"`
	EngagementName string  `json:"engagementName"`
	Type           string  `json:"type"`
	Text           string  `json:"text"`
	FromStageName  string  `json:"fromStageName"`
	ToStageName    string  `json:"toStageName"`
	CreatedAt      string  `json:"createdAt"`
}

// workspaceHome serves the resume dashboard for one workspace. The reader
// gate is workspace:read (403 otherwise); sections inside degrade
// per-resource in the engagement query and never surface unreadable rows.
func (h *Handler) workspaceHome(w http.ResponseWriter, r *http.Request) {
	secret, ok := sessionSecret(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "session-required", "A valid session is required.", requestID(r))
		return
	}
	ctx := r.Context()
	started := time.Now()
	var sessionElapsed, homeElapsed time.Duration
	defer func() {
		h.logSlowRequestPhases(ctx, requestID(r), "workspace-home", []requestPhase{
			{"session", sessionElapsed},
			{"home", homeElapsed},
			{"total", time.Since(started)},
		})
	}()
	sessionStarted := time.Now()
	session, err := h.identity.AuthenticateSession(ctx, secret)
	sessionElapsed = time.Since(sessionStarted)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return
	}
	parsed, parseErr := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if parseErr != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return
	}
	workspaceID := identity.WorkspaceID(parsed)
	actor := identity.Principal{UserID: session.UserID, WorkspaceID: workspaceID, AuthMethod: "session"}
	homeStarted := time.Now()
	home, err := h.home.WorkspaceHome(ctx, actor, workspaceID)
	homeElapsed = time.Since(homeStarted)
	if err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		} else {
			writeProblem(w, http.StatusInternalServerError, "workspace-home-failed", "Unable to load workspace home.", requestID(r))
		}
		return
	}
	workspaceName := home.WorkspaceName
	permissions := home.Permissions
	actions := make([]homeActionJSON, 0, len(home.DueActions))
	for _, action := range home.DueActions {
		actions = append(actions, homeActionJSON{action.ClientID.String(), action.ClientName, action.EngagementID.String(), action.EngagementName, action.Text, action.DueDate, action.Overdue})
	}
	stages := make([]homeStageJSON, 0, len(home.Stages))
	for _, stage := range home.Stages {
		stages = append(stages, homeStageJSON{stage.Stage.ID.String(), stage.Stage.Name, stage.Count})
	}
	activity := make([]homeActivityJSON, 0, len(home.Activity))
	for _, event := range home.Activity {
		entry := homeActivityJSON{Kind: event.Kind, ClientName: event.ClientName, EngagementName: event.EngagementName, Type: event.Type, Text: event.Text, FromStageName: event.FromStageName, ToStageName: event.ToStageName, CreatedAt: event.CreatedAt}
		if event.ClientID != nil {
			value := event.ClientID.String()
			entry.ClientID = &value
		}
		if event.EngagementID != nil {
			value := event.EngagementID.String()
			entry.EngagementID = &value
		}
		activity = append(activity, entry)
	}
	writeJSON(w, http.StatusOK, struct {
		WorkspaceID       int64              `json:"workspaceId"`
		WorkspaceName     string             `json:"workspaceName"`
		Permissions       []string           `json:"permissions"`
		OverdueCount      int                `json:"overdueCount"`
		TodayCount        int                `json:"todayCount"`
		ActionsAvailable  bool               `json:"actionsAvailable"`
		DueActions        []homeActionJSON   `json:"dueActions"`
		StagesAvailable   bool               `json:"stagesAvailable"`
		Stages            []homeStageJSON    `json:"stages"`
		ActivityAvailable bool               `json:"activityAvailable"`
		Activity          []homeActivityJSON `json:"activity"`
	}{
		WorkspaceID: parsed, WorkspaceName: workspaceName, Permissions: permissions,
		OverdueCount: home.OverdueCount, TodayCount: home.TodayCount,
		ActionsAvailable: home.ActionsAvailable, DueActions: actions,
		StagesAvailable: home.StagesAvailable, Stages: stages,
		ActivityAvailable: home.ActivityAvailable, Activity: activity,
	})
}

type settingsFeaturesJSON struct {
	Clients      bool `json:"clients"`
	Transactions bool `json:"transactions"`
	Files        bool `json:"files"`
	Finance      bool `json:"finance"`
	AI           bool `json:"ai,omitempty"`
}

// workspaceSettingsLanding serves the settings hub facts for one workspace.
// The gate is workspace:read (403 otherwise); role, permissions, and feature
// availability are recomputed from current membership on this request.
func (h *Handler) workspaceSettingsLanding(w http.ResponseWriter, r *http.Request) {
	secret, ok := sessionSecret(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "session-required", "A valid session is required.", requestID(r))
		return
	}
	ctx := r.Context()
	session, err := h.identity.AuthenticateSession(ctx, secret)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return
	}
	parsed, parseErr := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if parseErr != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return
	}
	workspaceID := identity.WorkspaceID(parsed)
	principal, err := h.identity.Authorize(ctx, session.UserID, workspaceID, identity.WorkspaceRead)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return
	}
	workspaceName := ""
	if summaries, listErr := h.identity.ListWorkspaces(ctx, session.UserID); listErr == nil {
		for _, summary := range summaries {
			if summary.ID == workspaceID {
				workspaceName = summary.Name
			}
		}
	}
	permissions := make([]string, 0, len(principal.Permissions))
	for permission, allowed := range principal.Permissions {
		if allowed {
			permissions = append(permissions, string(permission))
		}
	}
	slices.Sort(permissions)
	feature := func(name string) bool {
		available, featureErr := h.identity.FeatureAvailable(ctx, workspaceID, name)
		return featureErr == nil && available
	}
	writeJSON(w, http.StatusOK, struct {
		WorkspaceID   int64                `json:"workspaceId"`
		WorkspaceName string               `json:"workspaceName"`
		Role          identity.Role        `json:"role"`
		Permissions   []string             `json:"permissions"`
		Features      settingsFeaturesJSON `json:"features"`
	}{
		WorkspaceID: parsed, WorkspaceName: workspaceName, Role: principal.Role, Permissions: permissions,
		Features: settingsFeaturesJSON{Clients: feature("clients"), Transactions: feature("transactions"), Files: feature("files"), Finance: feature("finance"), AI: h.ai != nil},
	})
}

// setupStatus reports whether first-owner setup is still available. When it
// is, it also issues the double-submit CSRF token the browser must echo in
// X-CSRF-Token on the create mutation. Unauthenticated: the service
// credential plus the exact-origin middleware check guard this operation.
func (h *Handler) setupStatus(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "setup-status-failed", "Unable to load setup status.", requestID(r))
		return
	}
	bootstrapped, err := h.identity.IsBootstrapped(r.Context())
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "setup-status-failed", "Unable to load setup status.", requestID(r))
		return
	}
	if bootstrapped {
		writeJSON(w, http.StatusOK, struct {
			Available          bool   `json:"available"`
			SetupTokenRequired bool   `json:"setupTokenRequired"`
			CSRFToken          string `json:"csrfToken"`
		}{Available: false, SetupTokenRequired: false, CSRFToken: ""})
		return
	}
	token, err := newCSRFToken()
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "setup-status-failed", "Unable to load setup status.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Available          bool   `json:"available"`
		SetupTokenRequired bool   `json:"setupTokenRequired"`
		CSRFToken          string `json:"csrfToken"`
	}{Available: true, SetupTokenRequired: h.setupTokenHash != "", CSRFToken: token})
}

func newCSRFToken() (string, error) {
	var value [32]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value[:]), nil
}

func setupCSRFCookie(r *http.Request) (string, bool) {
	for _, cookie := range r.Cookies() {
		if cookie.Name == "setup_csrf" && cookie.Value != "" {
			return cookie.Value, true
		}
	}
	return "", false
}

// createFirstOwner runs the existing Go bootstrap exactly once. A completed
// instance refuses with 409 here, and BootstrapFirstOwner's own guard is the
// race-safe backstop. On success it creates a session and returns the raw
// session/CSRF secrets only to the authenticated BFF service, which sets the
// host-only browser cookies; the secrets never enter browser page data.
func (h *Handler) createFirstOwner(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "setup-failed", "Unable to complete setup.", requestID(r))
		return
	}
	bootstrapped, err := h.identity.IsBootstrapped(r.Context())
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "setup-failed", "Unable to complete setup.", requestID(r))
		return
	}
	if bootstrapped {
		writeProblem(w, http.StatusConflict, "setup-unavailable", "Setup is already complete.", requestID(r))
		return
	}
	csrfCookie, ok := setupCSRFCookie(r)
	csrfHeader := r.Header.Get("X-CSRF-Token")
	if !ok || csrfHeader == "" || subtle.ConstantTimeCompare([]byte(csrfHeader), []byte(csrfCookie)) != 1 {
		writeProblem(w, http.StatusForbidden, "csrf-invalid", "A valid CSRF token is required.", requestID(r))
		return
	}
	var input struct {
		Email                string `json:"email"`
		Password             string `json:"password"`
		PasswordConfirmation string `json:"passwordConfirmation"`
		WorkspaceName        string `json:"workspaceName"`
		WorkspaceLocale      string `json:"workspaceLocale"`
		SetupToken           string `json:"setupToken"`
		SetupTokenFormat     string `json:"setupTokenFormat"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	token := input.SetupToken
	switch input.SetupTokenFormat {
	case "", "plain":
	case "base64":
		decoded, err := base64.StdEncoding.Strict().DecodeString(token)
		if err != nil || strings.ContainsAny(token, "\r\n") {
			token = ""
		} else {
			token = string(decoded)
		}
	default:
		token = ""
	}
	if h.setupTokenHash != "" && !identity.EqualSecretHash(token, h.setupTokenHash) {
		writeProblem(w, http.StatusForbidden, "setup-token-invalid", "The setup token is invalid.", requestID(r))
		return
	}
	if input.Password != input.PasswordConfirmation {
		writeProblem(w, http.StatusUnprocessableEntity, "password-mismatch", "The passwords do not match.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	result, err := h.identity.BootstrapFirstOwner(r.Context(), identity.BootstrapInput{
		Email: input.Email, Password: input.Password, WorkspaceName: input.WorkspaceName,
		WorkspaceLocale: input.WorkspaceLocale,
	}, audit)
	if errors.Is(err, identity.ErrAlreadyBootstrapped) {
		writeProblem(w, http.StatusConflict, "setup-unavailable", "Setup is already complete.", requestID(r))
		return
	}
	if errors.Is(err, identity.ErrInvalidBootstrap) {
		writeProblem(w, http.StatusUnprocessableEntity, "invalid-bootstrap", "Enter a valid email, workspace name, and password.", requestID(r))
		return
	}
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "setup-failed", "Unable to complete setup.", requestID(r))
		return
	}
	session, err := h.identity.CreateSession(r.Context(), result.UserID, "local", "", 0, audit)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "setup-failed", "Unable to complete setup.", requestID(r))
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		UserID        identity.UserID      `json:"userId"`
		WorkspaceID   identity.WorkspaceID `json:"workspaceId"`
		SessionID     string               `json:"sessionId"`
		ExpiresAt     time.Time            `json:"expiresAt"`
		SessionSecret string               `json:"sessionSecret"`
		CSRFSecret    string               `json:"csrfSecret"`
	}{result.UserID, result.WorkspaceID, session.ID, session.ExpiresAt, session.Secret, session.CSRFSecret})
}

type oidcProviderJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// signInContext is the unauthenticated login-page read: configured OIDC
// providers for handoff buttons, whether first-owner setup still owns
// /login, and the sanitized return target. Service credential only.
func (h *Handler) signInContext(w http.ResponseWriter, r *http.Request) {
	bootstrapped, err := h.identity.IsBootstrapped(r.Context())
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "sign-in-context-failed", "Unable to load sign-in options.", requestID(r))
		return
	}
	providers := make([]oidcProviderJSON, 0)
	if h.oidc != nil {
		for _, provider := range h.oidc.Providers() {
			providers = append(providers, oidcProviderJSON{ID: provider.ID, Name: provider.Name})
		}
	}
	writeJSON(w, http.StatusOK, struct {
		OIDCProviders  []oidcProviderJSON `json:"oidcProviders"`
		SetupAvailable bool               `json:"setupAvailable"`
		ReturnTo       string             `json:"returnTo"`
	}{OIDCProviders: providers, SetupAvailable: !bootstrapped, ReturnTo: safeReturnTo(r.URL.Query().Get("returnTo"))})
}

type oidcBeginResult struct {
	AuthorizeURL   string    `json:"authorizeUrl"`
	BrowserSession string    `json:"browserSession"`
	State          string    `json:"state"`
	PKCEVerifier   string    `json:"pkceVerifier"`
	Nonce          string    `json:"nonce"`
	ProviderID     string    `json:"providerId"`
	ReturnTo       string    `json:"returnTo"`
	ExpiresAt      time.Time `json:"expiresAt"`
}

// oidcBegin starts the existing Go OIDC login transaction for one configured
// provider and returns everything the BFF needs to set the short-lived flow
// cookies and redirect the browser. Unauthenticated like sign-in: the BFF
// forwards only the oidc_browser cookie it holds; Go generates one when the
// browser has none yet. Unknown or unconfigured providers fail closed with
// the same generic 404 the legacy route returned, and returnTo is sanitized
// here so an open redirect can never enter the flow.
func (h *Handler) oidcBegin(w http.ResponseWriter, r *http.Request) {
	if h.oidc == nil {
		writeProblem(w, http.StatusNotFound, "oidc-provider-unavailable", "The identity provider is unavailable.", requestID(r))
		return
	}
	browserSession, _ := cookieValue(r, "oidc_browser")
	if browserSession == "" {
		var err error
		browserSession, err = newCSRFToken()
		if err != nil {
			writeProblem(w, http.StatusInternalServerError, "oidc-begin-failed", "Unable to start sign-in. Please try again.", requestID(r))
			return
		}
	}
	providerID := r.PathValue("providerId")
	transaction, authorizeURL, err := h.oidc.Begin(r.Context(), h.identity, providerID, browserSession)
	if errors.Is(err, identity.ErrUnknownOIDCProvider) {
		writeProblem(w, http.StatusNotFound, "oidc-provider-unavailable", "The identity provider is unavailable.", requestID(r))
		return
	}
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "oidc-begin-failed", "Unable to start sign-in. Please try again.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, oidcBeginResult{
		AuthorizeURL:   authorizeURL,
		BrowserSession: browserSession,
		State:          transaction.State,
		PKCEVerifier:   transaction.PKCEVerifier,
		Nonce:          transaction.Nonce,
		ProviderID:     providerID,
		ReturnTo:       safeReturnTo(r.URL.Query().Get("returnTo")),
		ExpiresAt:      transaction.ExpiresAt,
	})
}

type signInResult struct {
	Outcome            string     `json:"outcome"`
	SessionSecret      string     `json:"sessionSecret,omitempty"`
	CSRFSecret         string     `json:"csrfSecret,omitempty"`
	ExpiresAt          *time.Time `json:"expiresAt,omitempty"`
	ChallengeToken     string     `json:"challengeToken,omitempty"`
	ChallengeExpiresAt *time.Time `json:"challengeExpiresAt,omitempty"`
	ReturnTo           string     `json:"returnTo"`
}

// signIn reuses the legacy local credential path. Secrets go only to the
// authenticated BFF (which sets the __Host cookies); MFA-enrolled users get
// a challenge handoff and never a session from the password alone. Every
// credential failure is the same generic problem, so the response cannot
// enumerate accounts.
func (h *Handler) signIn(w http.ResponseWriter, r *http.Request) {
	const (
		signInTimeout   = 10 * time.Second
		signInSlowPhase = 500 * time.Millisecond
	)
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		ReturnTo string `json:"returnTo"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	started := time.Now()
	var credentialElapsed, mfaElapsed, sessionElapsed time.Duration
	ctx, cancel := context.WithTimeout(r.Context(), signInTimeout)
	defer cancel()
	requestID := requestID(r)
	logSignIn := func(outcome string) {
		total := time.Since(started)
		h.logger.InfoContext(ctx, "sign-in phases",
			"request_id", requestID,
			"outcome", outcome,
			"credential_ms", credentialElapsed.Milliseconds(),
			"mfa_ms", mfaElapsed.Milliseconds(),
			"session_ms", sessionElapsed.Milliseconds(),
			"total_ms", total.Milliseconds(),
		)
		phases := []struct {
			name    string
			elapsed time.Duration
		}{
			{"credential", credentialElapsed},
			{"mfa", mfaElapsed},
			{"session", sessionElapsed},
			{"total", total},
		}
		for _, phase := range phases {
			if phase.elapsed >= signInSlowPhase {
				h.logger.WarnContext(ctx, "slow sign-in phase",
					"request_id", requestID,
					"phase", phase.name,
					"duration_ms", phase.elapsed.Milliseconds(),
				)
			}
		}
	}
	audit := identity.AuditContext{RequestID: requestID, SourceAddress: r.RemoteAddr}
	credentialStarted := time.Now()
	userID, err := h.identity.AuthenticateLocal(ctx, input.Email, input.Password)
	credentialElapsed = time.Since(credentialStarted)
	if err != nil {
		if ctx.Err() != nil {
			logSignIn("sign_in_failed")
			writeProblem(w, http.StatusInternalServerError, "sign-in-failed", "Unable to sign in. Please try again.", requestID)
			return
		}
		logSignIn("invalid_credentials")
		writeProblem(w, http.StatusUnauthorized, "invalid-credentials", "The email or password is invalid.", requestID)
		return
	}
	returnTo := safeReturnTo(input.ReturnTo)
	mfaStarted := time.Now()
	enrolled, mfaErr := h.identity.MFAEnrolled(ctx, userID)
	if mfaErr != nil {
		mfaElapsed = time.Since(mfaStarted)
		logSignIn("sign_in_failed")
		writeProblem(w, http.StatusInternalServerError, "sign-in-failed", "Unable to sign in. Please try again.", requestID)
		return
	}
	if enrolled {
		challenge, challengeErr := h.identity.BeginMFALogin(ctx, userID, audit)
		mfaElapsed = time.Since(mfaStarted)
		if challengeErr != nil {
			logSignIn("sign_in_failed")
			writeProblem(w, http.StatusInternalServerError, "sign-in-failed", "Unable to sign in. Please try again.", requestID)
			return
		}
		logSignIn("mfa_required")
		expires := challenge.ExpiresAt
		writeJSON(w, http.StatusOK, signInResult{Outcome: "mfa_required", ChallengeToken: challenge.Token, ChallengeExpiresAt: &expires, ReturnTo: returnTo})
		return
	}
	mfaElapsed = time.Since(mfaStarted)
	sessionStarted := time.Now()
	session, err := h.identity.CreateSession(ctx, userID, "local", "", 0, audit)
	sessionElapsed = time.Since(sessionStarted)
	if err != nil {
		logSignIn("sign_in_failed")
		writeProblem(w, http.StatusInternalServerError, "sign-in-failed", "Unable to sign in. Please try again.", requestID)
		return
	}
	logSignIn("signed_in")
	expires := session.ExpiresAt
	writeJSON(w, http.StatusOK, signInResult{Outcome: "signed_in", SessionSecret: session.Secret, CSRFSecret: session.CSRFSecret, ExpiresAt: &expires, ReturnTo: returnTo})
}

const oidcCallbackFailedDetail = "The identity provider sign-in could not be completed."

// oidcCallback completes one login-purpose OIDC transaction through the
// existing Go registry, mirroring the legacy callback's login branch. The
// BFF forwards the provider code/state in the JSON body (never a URL or log
// line) plus the short-lived flow cookies set at initiation; the state is
// compared against its cookie in constant time before any exchange, and the
// return target comes only from the state-bound initiation cookie the BFF
// forwards, sanitized here — the callback query can never supply it.
// Secrets go only to the authenticated BFF. MFA-enrolled users get the same
// challenge handoff as password sign-in, never a session from the provider
// response alone. Link and ownership purposes are separate flows and are
// rejected here. Every provider-side failure is one generic problem.
func (h *Handler) oidcCallback(w http.ResponseWriter, r *http.Request) {
	fail := func() {
		writeProblem(w, http.StatusUnauthorized, "oidc-callback-failed", oidcCallbackFailedDetail, requestID(r))
	}
	if h.oidc == nil {
		fail()
		return
	}
	var input struct {
		ProviderID string `json:"providerId"`
		Code       string `json:"code"`
		State      string `json:"state"`
		Error      string `json:"error"`
		ReturnTo   string `json:"returnTo"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	flow, flowOK := cookieValue(r, "oidc_flow")
	browserSession, browserOK := cookieValue(r, "oidc_browser")
	stateCookie, stateOK := cookieValue(r, "oidc_state")
	verifier, verifierOK := cookieValue(r, "oidc_verifier")
	nonce, nonceOK := cookieValue(r, "oidc_nonce")
	if !flowOK || flow != "login" || input.Error != "" || input.ProviderID == "" ||
		input.Code == "" || input.State == "" || !browserOK || !verifierOK || !nonceOK ||
		!stateOK || subtle.ConstantTimeCompare([]byte(stateCookie), []byte(input.State)) != 1 {
		fail()
		return
	}
	redirectURI, ok := h.oidc.RedirectURL(input.ProviderID)
	if !ok {
		fail()
		return
	}
	ctx := r.Context()
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	completion, err := h.oidc.CompleteFlow(ctx, h.identity, input.ProviderID, browserSession, input.State, verifier, nonce, redirectURI, input.Code)
	if err != nil || completion.Purpose != identity.OIDCPurposeLogin {
		fail()
		return
	}
	userID, err := h.identity.AuthenticateOIDC(ctx, completion.Claims, audit)
	if err != nil {
		fail()
		return
	}
	unavailable := func() {
		writeProblem(w, http.StatusInternalServerError, "oidc-callback-failed", "Unable to sign in. Please try again.", requestID(r))
	}
	enrolled, err := h.identity.MFAEnrolled(ctx, userID)
	if err != nil {
		unavailable()
		return
	}
	returnTo := safeReturnTo(input.ReturnTo)
	if enrolled {
		challenge, err := h.identity.BeginMFALoginWithMethod(ctx, userID, "oidc", input.ProviderID, audit)
		if err != nil {
			unavailable()
			return
		}
		expires := challenge.ExpiresAt
		writeJSON(w, http.StatusOK, signInResult{Outcome: "mfa_required", ChallengeToken: challenge.Token, ChallengeExpiresAt: &expires, ReturnTo: returnTo})
		return
	}
	session, err := h.identity.CreateSession(ctx, userID, "oidc", input.ProviderID, 0, audit)
	if err != nil {
		unavailable()
		return
	}
	expires := session.ExpiresAt
	writeJSON(w, http.StatusOK, signInResult{Outcome: "signed_in", SessionSecret: session.Secret, CSRFSecret: session.CSRFSecret, ExpiresAt: &expires, ReturnTo: returnTo})
}

// passwordResetRequest reuses the legacy reset service. A well-formed
// address always gets the identical accepted response, so the reply cannot
// enumerate accounts; only a known account triggers the reset email. A
// malformed address is a field-level 422, as format reveals nothing about
// existence. Unauthenticated like sign-in: exact origin (middleware) only.
func (h *Handler) passwordResetRequest(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "password-reset-failed", "Unable to request a password reset. Please try again.", requestID(r))
		return
	}
	var input struct {
		Email string `json:"email"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	if !validResetEmail(input.Email) {
		writeProblem(w, http.StatusUnprocessableEntity, "invalid-email", "Enter a valid email address.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	reset, err := h.identity.BeginPasswordReset(r.Context(), input.Email, audit)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "password-reset-failed", "Unable to request a password reset. Please try again.", requestID(r))
		return
	}
	if reset.Secret != "" && h.resetCatalog != nil && appmail.Enabled(h.resetMailer) {
		link := "/password-reset/" + url.PathEscape(reset.Secret)
		if strings.TrimSpace(h.resetPublicURL) != "" {
			link = strings.TrimRight(h.resetPublicURL, "/") + link
		}
		locale := h.resetCatalog.Resolve("", "", "", r.Header.Get("Accept-Language"))
		_ = h.resetMailer.Send(r.Context(), reset.Email,
			h.resetCatalog.Translate(locale, "email.password_reset_subject", nil),
			h.resetCatalog.Translate(locale, "email.password_reset_body", map[string]any{"link": link}))
	}
	writeJSON(w, http.StatusAccepted, struct {
		Accepted bool `json:"accepted"`
	}{Accepted: true})
}

// validResetEmail mirrors identity.normalizeEmail exactly, so the 422 here
// and the service's own normalization never disagree.
func validResetEmail(raw string) bool {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" || len(value) > 320 {
		return false
	}
	parsed, err := mail.ParseAddress(value)
	return err == nil && parsed.Address == value
}

type passwordResetTokenStatus struct {
	Valid bool `json:"valid"`
}

// passwordResetTokenCheck reports whether a reset token is currently usable
// without consuming it. The token travels in the JSON body only — never a
// URL, log line, or page data — and Go's exact-origin middleware plus the
// service credential guard this unauthenticated read.
func (h *Handler) passwordResetTokenCheck(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "password-reset-check-failed", "Unable to check the reset link. Please try again.", requestID(r))
		return
	}
	var input struct {
		Token string `json:"token"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	valid, err := h.identity.PasswordResetTokenValid(r.Context(), input.Token)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "password-reset-check-failed", "Unable to check the reset link. Please try again.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, passwordResetTokenStatus{Valid: valid})
}

// completePasswordReset consumes a reset token through the existing Go
// service. Token validity is checked first so a weak password on a dead
// link reports the dead link; the service then distinguishes a strength
// failure (token stays usable) from a consumed or expired token.
func (h *Handler) completePasswordReset(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "password-reset-failed", "Unable to reset the password. Please try again.", requestID(r))
		return
	}
	var input struct {
		Token                string `json:"token"`
		Password             string `json:"password"`
		PasswordConfirmation string `json:"passwordConfirmation"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	valid, err := h.identity.PasswordResetTokenValid(r.Context(), input.Token)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "password-reset-failed", "Unable to reset the password. Please try again.", requestID(r))
		return
	}
	if !valid {
		writeProblem(w, http.StatusUnprocessableEntity, "password-reset-token-invalid", "This password reset link is invalid or has expired.", requestID(r))
		return
	}
	if input.Password != input.PasswordConfirmation {
		writeProblem(w, http.StatusUnprocessableEntity, "password-mismatch", "The passwords do not match.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	err = h.identity.CompletePasswordReset(r.Context(), input.Token, input.Password, audit)
	switch {
	case errors.Is(err, identity.ErrInvalidPassword):
		writeProblem(w, http.StatusUnprocessableEntity, "password-invalid", "The password must be 12 to 1024 characters.", requestID(r))
	case errors.Is(err, identity.ErrInvalidReset):
		writeProblem(w, http.StatusUnprocessableEntity, "password-reset-token-invalid", "This password reset link is invalid or has expired.", requestID(r))
	case err != nil:
		writeProblem(w, http.StatusInternalServerError, "password-reset-failed", "Unable to reset the password. Please try again.", requestID(r))
	default:
		writeJSON(w, http.StatusOK, struct {
			Completed bool `json:"completed"`
		}{Completed: true})
	}
}

type emailVerificationTokenStatus struct {
	Valid bool `json:"valid"`
}

// emailVerificationTokenCheck reports whether a verification token is
// currently usable without consuming it. The token travels in the JSON
// body only — never a URL, log line, or page data — and Go's exact-origin
// middleware plus the service credential guard this unauthenticated read.
// VerifyEmail ignores any session (the legacy link works signed in or
// out), so no session or CSRF check applies here.
func (h *Handler) emailVerificationTokenCheck(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "email-verification-check-failed", "Unable to check the verification link. Please try again.", requestID(r))
		return
	}
	var input struct {
		Token string `json:"token"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	valid, err := h.identity.EmailVerificationTokenValid(r.Context(), input.Token)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "email-verification-check-failed", "Unable to check the verification link. Please try again.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, emailVerificationTokenStatus{Valid: valid})
}

// completeEmailVerification consumes a verification token through the
// existing Go service. Unknown, expired, and reused tokens are the one
// invalid state the service reports, and the response matches it.
func (h *Handler) completeEmailVerification(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "email-verification-failed", "Unable to verify the email. Please try again.", requestID(r))
		return
	}
	var input struct {
		Token string `json:"token"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	err := h.identity.VerifyEmail(r.Context(), input.Token, audit)
	switch {
	case errors.Is(err, identity.ErrInvalidVerification):
		writeProblem(w, http.StatusUnprocessableEntity, "email-verification-token-invalid", "The email verification link is invalid or expired.", requestID(r))
	case err != nil:
		writeProblem(w, http.StatusInternalServerError, "email-verification-failed", "Unable to verify the email. Please try again.", requestID(r))
	default:
		writeJSON(w, http.StatusOK, struct {
			Completed bool `json:"completed"`
		}{Completed: true})
	}
}

const mfaChallengeEndedDetail = "The verification attempt ended. It may have expired or had too many failed attempts. Sign in again to retry."

type mfaVerifiedResult struct {
	SessionSecret string    `json:"sessionSecret"`
	CSRFSecret    string    `json:"csrfSecret"`
	ExpiresAt     time.Time `json:"expiresAt"`
	ReturnTo      string    `json:"returnTo"`
}

// mfaContext is the partial-auth read behind /mfa: enrolled methods, expiry,
// and a fresh double-submit CSRF token for the challenge cookie forwarded by
// the BFF. Invalid, consumed, locked, or expired is one generic ended state.
func (h *Handler) mfaContext(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "mfa-context-failed", "Unable to load verification options.", requestID(r))
		return
	}
	token, ok := cookieValue(r, "mfa_challenge")
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "mfa-challenge-invalid", mfaChallengeEndedDetail, requestID(r))
		return
	}
	options, err := h.identity.MFALoginOptions(r.Context(), token)
	if errors.Is(err, identity.ErrInvalidMFAChallenge) {
		writeProblem(w, http.StatusUnauthorized, "mfa-challenge-invalid", mfaChallengeEndedDetail, requestID(r))
		return
	}
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "mfa-context-failed", "Unable to load verification options.", requestID(r))
		return
	}
	csrf, err := newCSRFToken()
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "mfa-context-failed", "Unable to load verification options.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Methods        []string        `json:"methods"`
		PasskeyOptions json.RawMessage `json:"passkeyOptions,omitempty"`
		ExpiresAt      time.Time       `json:"expiresAt"`
		CSRFToken      string          `json:"csrfToken"`
	}{Methods: options.Methods, PasskeyOptions: options.PasskeyJSON, ExpiresAt: options.ExpiresAt, CSRFToken: csrf})
}

func (h *Handler) mfaVerifyTOTP(w http.ResponseWriter, r *http.Request) { h.mfaVerifyCode(w, r, false) }

func (h *Handler) mfaVerifyRecovery(w http.ResponseWriter, r *http.Request) {
	h.mfaVerifyCode(w, r, true)
}

func (h *Handler) mfaVerifyCode(w http.ResponseWriter, r *http.Request, recovery bool) {
	token, ok := h.mfaGuard(w, r)
	if !ok {
		return
	}
	var input struct {
		Code     string `json:"code"`
		ReturnTo string `json:"returnTo"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	var session identity.NewSession
	var err error
	codeDetail := "The verification code is invalid."
	if recovery {
		session, err = h.identity.CompleteRecoveryLogin(r.Context(), token, input.Code, audit)
		codeDetail = "The recovery code is invalid."
	} else {
		session, err = h.identity.CompleteTOTPLogin(r.Context(), token, input.Code, audit)
	}
	h.writeMFAComplete(w, r, token, session, err, safeReturnTo(input.ReturnTo), codeDetail)
}

// mfaVerifyPasskey hands the untouched request to WebAuthn completion, which
// reads the assertion from the body. BFF forwards browser assertion verbatim.
func (h *Handler) mfaVerifyPasskey(w http.ResponseWriter, r *http.Request) {
	token, ok := h.mfaGuard(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	session, err := h.identity.CompletePasskeyLogin(r.Context(), token, r, audit)
	h.writeMFAComplete(w, r, token, session, err, "/", "The passkey verification failed.")
}

func (h *Handler) mfaCancel(w http.ResponseWriter, r *http.Request) {
	token, ok := h.mfaGuard(w, r)
	if !ok {
		return
	}
	if err := h.identity.CancelMFALogin(r.Context(), token); err != nil {
		writeProblem(w, http.StatusInternalServerError, "mfa-failed", "Unable to complete verification. Please try again.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Outcome string `json:"outcome"`
	}{Outcome: "canceled"})
}

// mfaGuard: double-submit CSRF plus live challenge cookie, before any attempt reserved.
func (h *Handler) mfaGuard(w http.ResponseWriter, r *http.Request) (string, bool) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "mfa-failed", "Unable to complete verification. Please try again.", requestID(r))
		return "", false
	}
	if !validMFAFormCSRF(r) {
		writeProblem(w, http.StatusForbidden, "csrf-invalid", "A valid CSRF token is required.", requestID(r))
		return "", false
	}
	token, ok := cookieValue(r, "mfa_challenge")
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "mfa-challenge-invalid", mfaChallengeEndedDetail, requestID(r))
		return "", false
	}
	return token, true
}

func (h *Handler) writeMFAComplete(w http.ResponseWriter, r *http.Request, token string, session identity.NewSession, err error, returnTo, codeDetail string) {
	if err == nil {
		writeJSON(w, http.StatusOK, mfaVerifiedResult{SessionSecret: session.Secret, CSRFSecret: session.CSRFSecret, ExpiresAt: session.ExpiresAt, ReturnTo: returnTo})
		return
	}
	if errors.Is(err, identity.ErrInvalidMFACode) {
		writeProblem(w, http.StatusUnauthorized, "invalid-mfa-code", codeDetail, requestID(r))
		return
	}
	if errors.Is(err, identity.ErrInvalidMFAChallenge) {
		// Failed passkey also reports invalid challenge while challenge stays live; recheck.
		if _, optionsErr := h.identity.MFALoginOptions(r.Context(), token); optionsErr != nil {
			if errors.Is(optionsErr, identity.ErrInvalidMFAChallenge) {
				writeProblem(w, http.StatusUnauthorized, "mfa-challenge-invalid", mfaChallengeEndedDetail, requestID(r))
			} else {
				writeProblem(w, http.StatusInternalServerError, "mfa-failed", "Unable to complete verification. Please try again.", requestID(r))
			}
			return
		}
		writeProblem(w, http.StatusUnauthorized, "invalid-mfa-code", codeDetail, requestID(r))
		return
	}
	writeProblem(w, http.StatusInternalServerError, "mfa-failed", "Unable to complete verification. Please try again.", requestID(r))
}

func cookieValue(r *http.Request, name string) (string, bool) {
	for _, cookie := range r.Cookies() {
		if cookie.Name == name && cookie.Value != "" {
			return cookie.Value, true
		}
	}
	return "", false
}

func validMFAFormCSRF(r *http.Request) bool {
	cookie, ok := cookieValue(r, "mfa_csrf")
	header := r.Header.Get("X-CSRF-Token")
	return ok && header != "" && subtle.ConstantTimeCompare([]byte(header), []byte(cookie)) == 1
}

// safeReturnTo accepts only same-origin local paths. Anything else —
// absolute or protocol-relative URLs, backslash tricks, control
// characters, or a bounce back to /login or /setup — collapses to "/".
func safeReturnTo(value string) string {
	if value == "" || len(value) > 2048 || strings.Contains(value, "\\") {
		return "/"
	}
	for _, c := range value {
		if c < 0x20 || c == 0x7f {
			return "/"
		}
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" || parsed.Path == "" || parsed.Path[0] != '/' || strings.HasPrefix(parsed.Path, "//") {
		return "/"
	}
	if parsed.Path == "/login" || parsed.Path == "/setup" {
		return "/"
	}
	return parsed.RequestURI()
}

func sessionSecret(r *http.Request) (string, bool) {
	cookies := r.Cookies()
	if len(cookies) != 1 || cookies[0].Name != "session" || cookies[0].Value == "" {
		return "", false
	}
	return cookies[0].Value, true
}

func bearerMatches(header, credential string) bool {
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) || len(header) != len(prefix)+len(credential) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(header[len(prefix):]), []byte(credential)) == 1
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeProblem(w http.ResponseWriter, status int, code, detail, requestID string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "urn:dynamis-code:problem:" + code, "title": http.StatusText(status), "status": status, "detail": detail, "instance": "urn:request:" + requestID, "code": code, "requestId": requestID})
}

func newRequestID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "unavailable"
	}
	return base64.RawURLEncoding.EncodeToString(value[:])
}

func validRequestID(value string) bool {
	if len(value) < 1 || len(value) > 128 {
		return false
	}
	for _, r := range value {
		if r < 0x21 || r > 0x7e {
			return false
		}
	}
	return true
}

// Request IDs are kept local to this private adapter to avoid widening public HTTP APIs.
func contextWithRequestID(r *http.Request, id string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id))
}

type requestIDKey struct{}

func requestID(r *http.Request) string {
	value, _ := r.Context().Value(requestIDKey{}).(string)
	return value
}
