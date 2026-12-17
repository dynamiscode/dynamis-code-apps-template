package identityusecases

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	ident "example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

const privateUIPrefix = "/_internal/ui/v1"

// routeCodec holds the identity service used by request decoders that need to
// resolve the session cookie into the session ID or authentication method the
// domain service expects (account security and ownership actions).
type routeCodec struct {
	service *ident.Service
}

func newRouteCodec(service *ident.Service) *routeCodec {
	return &routeCodec{service: service}
}

func uiBinding(method, path string, status int, decode func(*http.Request) (json.RawMessage, error)) usecases.Option {
	if decode == nil {
		decode = decodeEmpty
	}
	return usecases.WithRoute(usecases.RouteBinding{
		Surface: usecases.SurfacePrivateUI, Method: method,
		Path: privateUIPrefix + path, SuccessStatus: status, DecodeRequest: decode,
	})
}

func apiBinding(method, path string, status int, decode func(*http.Request) (json.RawMessage, error)) usecases.Option {
	if decode == nil {
		decode = decodeEmpty
	}
	return usecases.WithRoute(usecases.RouteBinding{
		Surface: usecases.SurfaceAPI, Method: method,
		Path: path, SuccessStatus: status, DecodeRequest: decode,
	})
}

func decodeEmpty(*http.Request) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}

func decodeStrictBody(r *http.Request, target any) error {
	if r.Body == nil {
		return nil
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(target)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func decodeLooseBody(r *http.Request, target any) error {
	if r.Body == nil {
		return nil
	}
	decoder := json.NewDecoder(r.Body)
	err := decoder.Decode(target)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func marshalRouteInput(value any) (json.RawMessage, error) {
	return json.Marshal(value)
}

func noQuery(r *http.Request) error {
	if len(r.URL.Query()) != 0 {
		return errors.New("the request parameters are invalid")
	}
	return nil
}

func singleQueryValue(r *http.Request, keys ...string) (map[string]string, error) {
	allowed := make(map[string]bool, len(keys))
	for _, key := range keys {
		allowed[key] = true
	}
	out := make(map[string]string, len(keys))
	for key, values := range r.URL.Query() {
		if !allowed[key] || len(values) != 1 {
			return nil, errors.New("the collection parameters are invalid")
		}
		out[key] = values[0]
	}
	return out, nil
}

func parsePositiveInt(raw, label string) (int, error) {
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 {
		return 0, fmt.Errorf("%s is invalid", label)
	}
	return value, nil
}

func parsePageLimit(values map[string]string, defaultPageSize, maxPageSize int) (int, int, error) {
	page := 1
	if raw := values["page"]; raw != "" {
		parsed, err := parsePositiveInt(raw, "page")
		if err != nil {
			return 0, 0, err
		}
		page = parsed
	}
	limit := 0
	if raw := values["limit"]; raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > maxPageSize {
			return 0, 0, errors.New("the page limit is invalid")
		}
		limit = parsed
	} else if values["page"] != "" {
		limit = defaultPageSize
	}
	return page, limit, nil
}

func parseSessionCookie(r *http.Request) (string, bool) {
	cookie, err := r.Cookie("session")
	if err != nil || cookie.Value == "" {
		return "", false
	}
	return cookie.Value, true
}

// singleCookieSecret mirrors the legacy strict session cookie extraction that
// account and workspace private UI routes use.
func singleCookieSecret(r *http.Request) (string, bool) {
	cookies := r.Cookies()
	if len(cookies) != 1 || cookies[0].Name != "session" || cookies[0].Value == "" {
		return "", false
	}
	return cookies[0].Value, true
}

func (c *routeCodec) sessionForRequest(r *http.Request) (ident.Session, string, error) {
	secret, ok := parseSessionCookie(r)
	if !ok {
		return ident.Session{}, "", ident.ErrInvalidSession
	}
	session, err := c.service.AuthenticateSession(r.Context(), secret)
	if err != nil {
		return ident.Session{}, "", err
	}
	return session, secret, nil
}

// ---- workspace members ----

func decodeMembersListUI(r *http.Request) (json.RawMessage, error) {
	values, err := singleQueryValue(r, "q", "email", "role", "sort", "page", "limit")
	if err != nil {
		return nil, err
	}
	input := membersListUseCaseInput{Query: strings.TrimSpace(values["q"]), Email: strings.TrimSpace(values["email"]), Role: values["role"]}
	if len(input.Query) > 320 || len(input.Email) > 320 {
		return nil, errors.New("the member list selection is invalid")
	}
	if input.Role != "" && input.Role != "owner" && input.Role != "admin" && input.Role != "member" {
		return nil, errors.New("the member list selection is invalid")
	}
	input.Sort = values["sort"]
	if input.Sort == "" {
		input.Sort = "email"
	}
	switch input.Sort {
	case "email", "-email", "role", "-role", "created_at", "-created_at":
	default:
		return nil, errors.New("the member list selection is invalid")
	}
	page := 1
	if raw := values["page"]; raw != "" {
		page, err = parsePositiveInt(raw, "page")
		if err != nil {
			return nil, errors.New("the member list selection is invalid")
		}
	}
	limit := 0
	if raw := values["limit"]; raw != "" {
		n, convErr := strconv.Atoi(raw)
		if convErr != nil || n < 0 || n > 100 {
			return nil, errors.New("the member list selection is invalid")
		}
		limit = n
	} else if values["page"] != "" {
		limit = 25
	}
	input.Page, input.Limit = page, limit
	return marshalRouteInput(input)
}

func decodeMembersListAPI(r *http.Request) (json.RawMessage, error) {
	values, err := singleQueryValue(r, "limit", "page")
	if err != nil {
		return nil, err
	}
	page, limit, err := parsePageLimit(values, 50, 100)
	if err != nil {
		return nil, err
	}
	if limit == 0 && values["page"] != "" {
		limit = 50
	}
	return marshalRouteInput(membersListUseCaseInput{Page: page, Limit: limit})
}

func decodeMemberRoleUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		MemberID int64  `json:"memberId"`
		Role     string `json:"role"`
		Confirm  bool   `json:"confirm"`
	}
	if err := decodeStrictBody(r, &body); err != nil {
		return nil, err
	}
	if body.MemberID <= 0 || !body.Confirm {
		return nil, errors.New("the requested member action is invalid")
	}
	return marshalRouteInput(memberRoleUseCaseInput{MemberID: body.MemberID, Role: body.Role})
}

func decodeMemberRoleAPI(r *http.Request) (json.RawMessage, error) {
	if err := noQuery(r); err != nil {
		return nil, err
	}
	memberID, _ := ident.ParseMemberID(r.PathValue("memberId"))
	var body struct {
		Role string `json:"role"`
	}
	if err := decodeLooseBody(r, &body); err != nil {
		return nil, err
	}
	return marshalRouteInput(memberRoleUseCaseInput{MemberID: int64(memberID), Role: body.Role})
}

func decodeMemberRemoveUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		MemberID int64 `json:"memberId"`
		Confirm  bool  `json:"confirm"`
	}
	if err := decodeStrictBody(r, &body); err != nil {
		return nil, err
	}
	if body.MemberID <= 0 || !body.Confirm {
		return nil, errors.New("the requested member action is invalid")
	}
	return marshalRouteInput(memberRemoveUseCaseInput{MemberID: body.MemberID})
}

func decodeMemberRemoveAPI(r *http.Request) (json.RawMessage, error) {
	if err := noQuery(r); err != nil {
		return nil, err
	}
	memberID, _ := ident.ParseMemberID(r.PathValue("memberId"))
	return marshalRouteInput(memberRemoveUseCaseInput{MemberID: int64(memberID)})
}

func decodeMemberIDPathAPI(r *http.Request) (json.RawMessage, error) {
	if err := noQuery(r); err != nil {
		return nil, err
	}
	memberID, _ := ident.ParseMemberID(r.PathValue("memberId"))
	return marshalRouteInput(memberRolesListUseCaseInput{MemberID: int64(memberID)})
}

func decodeMemberRolesSetAPI(r *http.Request) (json.RawMessage, error) {
	if err := noQuery(r); err != nil {
		return nil, err
	}
	memberID, _ := ident.ParseMemberID(r.PathValue("memberId"))
	var body struct {
		RoleIDs *[]string `json:"roleIds"`
	}
	if err := decodeLooseBody(r, &body); err != nil {
		return nil, err
	}
	if body.RoleIDs == nil {
		return nil, errors.New("the role IDs are required")
	}
	return marshalRouteInput(memberRolesSetUseCaseInput{MemberID: int64(memberID), RoleIDs: *body.RoleIDs})
}

// ---- workspace roles ----

func decodeRolesListUI(*http.Request) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}

func decodeRolesListAPI(r *http.Request) (json.RawMessage, error) {
	if err := noQuery(r); err != nil {
		return nil, err
	}
	return json.RawMessage(`{}`), nil
}

func decodeRoleIDPathUI(r *http.Request) (json.RawMessage, error) {
	roleID := r.PathValue("roleId")
	if roleID == "" {
		return nil, errors.New("roleId is required")
	}
	return marshalRouteInput(roleGetUseCaseInput{RoleID: roleID})
}

func decodeRoleIDPathAPI(r *http.Request) (json.RawMessage, error) {
	if err := noQuery(r); err != nil {
		return nil, err
	}
	roleID := r.PathValue("roleId")
	if roleID == "" {
		return nil, errors.New("roleId is required")
	}
	return marshalRouteInput(roleGetUseCaseInput{RoleID: roleID})
}

func decodeRoleCatalogAPI(r *http.Request) (json.RawMessage, error) {
	if err := noQuery(r); err != nil {
		return nil, err
	}
	return json.RawMessage(`{}`), nil
}

type roleDetailBody struct {
	Kind            string             `json:"kind"`
	ExpectedVersion int64              `json:"expectedVersion"`
	Name            string             `json:"name"`
	ParentIDs       []string           `json:"parentIds"`
	Grants          []roleGrantUseCase `json:"grants"`
	Search          string             `json:"search"`
	Page            int                `json:"page"`
	PreviewToken    string             `json:"previewToken"`
	Confirm         bool               `json:"confirm"`
}

// rolePathKind pins the role editor kind to the path mode exactly as the
// legacy private UI route does: "new" is create, any other id updates/deletes.
func rolePathKind(roleID, kind string) (string, string, error) {
	switch ident.RoleChangeKind(kind) {
	case ident.RoleChangeCreate:
		if roleID != "new" {
			return "", "", errors.New("the change is invalid")
		}
		return kind, "", nil
	case ident.RoleChangeUpdate, ident.RoleChangeDelete:
		if roleID == "new" {
			return "", "", errors.New("the change is invalid")
		}
		return kind, roleID, nil
	default:
		return "", "", errors.New("the change is invalid")
	}
}

func decodeRolePreviewUI(r *http.Request) (json.RawMessage, error) {
	var body roleDetailBody
	if err := decodeStrictBody(r, &body); err != nil {
		return nil, err
	}
	kind, roleID, err := rolePathKind(r.PathValue("roleId"), body.Kind)
	if err != nil {
		return nil, err
	}
	return marshalRouteInput(roleChangeUseCase{
		Kind: kind, RoleID: roleID, ExpectedVersion: body.ExpectedVersion,
		Draft:  roleDraftUseCase{Name: body.Name, ParentIDs: body.ParentIDs, Grants: body.Grants},
		Search: body.Search, Page: body.Page, Limit: 20, PreviewToken: body.PreviewToken,
	})
}

type roleChangePayload struct {
	Kind            string           `json:"kind"`
	RoleID          string           `json:"roleId"`
	ExpectedVersion int64            `json:"expectedVersion"`
	Draft           roleDraftUseCase `json:"draft"`
}

func decodeRolePreviewAPI(r *http.Request) (json.RawMessage, error) {
	values, err := singleQueryValue(r, "search", "page", "limit")
	if err != nil {
		return nil, err
	}
	page, limit, err := parsePageLimit(values, 50, 100)
	if err != nil {
		return nil, err
	}
	if limit == 0 {
		limit = 50
	}
	var body struct {
		Kind            string           `json:"kind"`
		RoleID          string           `json:"roleId"`
		ExpectedVersion int64            `json:"expectedVersion"`
		Draft           roleDraftUseCase `json:"draft"`
		PreviewToken    string           `json:"previewToken"`
	}
	if err := decodeLooseBody(r, &body); err != nil {
		return nil, err
	}
	return marshalRouteInput(roleChangeUseCase{
		Kind: body.Kind, RoleID: body.RoleID,
		ExpectedVersion: body.ExpectedVersion, Draft: body.Draft,
		Search: values["search"], Page: page, Limit: limit, PreviewToken: body.PreviewToken,
	})
}

func decodeRoleApplyUI(r *http.Request) (json.RawMessage, error) {
	var body roleDetailBody
	if err := decodeStrictBody(r, &body); err != nil {
		return nil, err
	}
	if !body.Confirm {
		return nil, errors.New("confirm is required")
	}
	kind, roleID, err := rolePathKind(r.PathValue("roleId"), body.Kind)
	if err != nil {
		return nil, err
	}
	return marshalRouteInput(roleChangeUseCase{
		Kind: kind, RoleID: roleID, ExpectedVersion: body.ExpectedVersion,
		Draft:  roleDraftUseCase{Name: body.Name, ParentIDs: body.ParentIDs, Grants: body.Grants},
		Search: body.Search, Page: body.Page, PreviewToken: body.PreviewToken, Confirm: true,
	})
}

func decodeRoleApplyAPI(r *http.Request) (json.RawMessage, error) {
	if err := noQuery(r); err != nil {
		return nil, err
	}
	var body struct {
		Change       roleChangePayload `json:"change"`
		PreviewToken string            `json:"previewToken"`
	}
	if err := decodeLooseBody(r, &body); err != nil {
		return nil, err
	}
	if body.PreviewToken == "" {
		return nil, errors.New("a preview token is required")
	}
	return marshalRouteInput(roleChangeUseCase{
		Kind: body.Change.Kind, RoleID: body.Change.RoleID,
		ExpectedVersion: body.Change.ExpectedVersion, Draft: body.Change.Draft,
		PreviewToken: body.PreviewToken, Confirm: true,
	})
}

// ---- invitations ----

func decodeInvitationsListUI(*http.Request) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}

func decodeInvitationsListAPI(r *http.Request) (json.RawMessage, error) {
	if err := noQuery(r); err != nil {
		return nil, err
	}
	return json.RawMessage(`{}`), nil
}

func decodeInvitationCheckUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		Email               string `json:"email"`
		ReplaceInvitationID string `json:"replaceInvitationId"`
	}
	if err := decodeStrictBody(r, &body); err != nil {
		return nil, err
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || len(email) > 320 {
		return nil, errors.New("enter a valid email address")
	}
	if body.ReplaceInvitationID != "" {
		if _, parseErr := ident.ParseInvitationID(body.ReplaceInvitationID); parseErr != nil {
			return nil, errors.New("the invitation to replace is invalid")
		}
	}
	return marshalRouteInput(invitationCheckUseCaseInput{Email: email, ReplaceInvitationID: body.ReplaceInvitationID})
}

func decodeInvitationRevokeUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		InvitationID string `json:"invitationId"`
		Confirm      bool   `json:"confirm"`
	}
	if err := decodeStrictBody(r, &body); err != nil {
		return nil, err
	}
	if _, err := ident.ParseInvitationID(body.InvitationID); err != nil {
		return nil, errors.New("the invitation was not found")
	}
	if !body.Confirm {
		return nil, errors.New("confirm is required")
	}
	return marshalRouteInput(invitationIDUseCaseInput{InvitationID: body.InvitationID, Confirm: true})
}

func decodeInvitationRevokeAPI(r *http.Request) (json.RawMessage, error) {
	if err := noQuery(r); err != nil {
		return nil, err
	}
	invitationID := r.PathValue("invitationId")
	return marshalRouteInput(invitationIDUseCaseInput{InvitationID: invitationID, Confirm: true})
}

// ---- API tokens ----

func decodeMemberTokensListUI(r *http.Request) (json.RawMessage, error) {
	values, err := singleQueryValue(r, "member_id")
	if err != nil {
		return nil, err
	}
	input := memberTokenListUseCaseInput{}
	if raw := values["member_id"]; raw != "" {
		parsed, convErr := strconv.ParseInt(raw, 10, 64)
		if convErr != nil || parsed <= 0 {
			return nil, errors.New("the member token selection is invalid")
		}
		input.MemberID = parsed
	}
	return marshalRouteInput(input)
}

func decodeMemberTokensListAPI(r *http.Request) (json.RawMessage, error) {
	if err := noQuery(r); err != nil {
		return nil, err
	}
	memberID, _ := ident.ParseMemberID(r.PathValue("memberId"))
	return marshalRouteInput(memberTokenListUseCaseInput{MemberID: int64(memberID)})
}

func parseScopesSpaceSeparated(raw string) []string {
	return strings.Fields(raw)
}

func decodeMemberTokenCreateUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		MemberID  int64  `json:"memberId"`
		Name      string `json:"name"`
		Scopes    string `json:"scopes"`
		ExpiresAt string `json:"expiresAt"`
	}
	if err := decodeStrictBody(r, &body); err != nil {
		return nil, err
	}
	if body.MemberID <= 0 {
		return nil, errors.New("the member token request is invalid")
	}
	if raw := strings.TrimSpace(body.ExpiresAt); raw != "" {
		if _, err := time.Parse("2006-01-02", raw); err != nil {
			return nil, errors.New("the member token expiry is invalid")
		}
		body.ExpiresAt = raw
	}
	return marshalRouteInput(memberTokenCreateUseCaseInput{
		MemberID: body.MemberID, Name: body.Name,
		Scopes: parseScopesSpaceSeparated(body.Scopes), ExpiresAt: body.ExpiresAt,
	})
}

func permissionStringsOf(values []ident.Permission) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		out = append(out, string(value))
	}
	return out
}

func decodeMemberTokenCreateAPI(r *http.Request) (json.RawMessage, error) {
	if err := noQuery(r); err != nil {
		return nil, err
	}
	memberID, _ := ident.ParseMemberID(r.PathValue("memberId"))
	var body struct {
		Name      string             `json:"name"`
		Scopes    []ident.Permission `json:"scopes"`
		ExpiresAt *time.Time         `json:"expiresAt"`
	}
	if err := decodeLooseBody(r, &body); err != nil {
		return nil, err
	}
	input := memberTokenCreateUseCaseInput{MemberID: int64(memberID), Name: body.Name, Scopes: permissionStringsOf(body.Scopes)}
	if body.ExpiresAt != nil {
		input.ExpiresAt = body.ExpiresAt.UTC().Format(time.RFC3339)
	}
	return marshalRouteInput(input)
}

func decodeMemberTokenUpdateUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		MemberID int64  `json:"memberId"`
		TokenID  int64  `json:"tokenId"`
		Scopes   string `json:"scopes"`
	}
	if err := decodeStrictBody(r, &body); err != nil {
		return nil, err
	}
	if body.MemberID <= 0 || body.TokenID <= 0 {
		return nil, errors.New("the member token request is invalid")
	}
	return marshalRouteInput(memberTokenUpdateUseCaseInput{
		MemberID: body.MemberID, TokenID: body.TokenID, Scopes: parseScopesSpaceSeparated(body.Scopes),
	})
}

func decodeMemberTokenUpdateAPI(r *http.Request) (json.RawMessage, error) {
	if err := noQuery(r); err != nil {
		return nil, err
	}
	memberID, _ := ident.ParseMemberID(r.PathValue("memberId"))
	tokenID, _ := ident.ParseAPITokenID(r.PathValue("tokenId"))
	var body struct {
		Scopes []ident.Permission `json:"scopes"`
	}
	if err := decodeLooseBody(r, &body); err != nil {
		return nil, err
	}
	return marshalRouteInput(memberTokenUpdateUseCaseInput{
		MemberID: int64(memberID), TokenID: int64(tokenID), Scopes: permissionStringsOf(body.Scopes),
	})
}

func decodeMemberTokenRevokeUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		MemberID int64 `json:"memberId"`
		TokenID  int64 `json:"tokenId"`
	}
	if err := decodeStrictBody(r, &body); err != nil {
		return nil, err
	}
	if body.MemberID <= 0 || body.TokenID <= 0 {
		return nil, errors.New("the member token request is invalid")
	}
	return marshalRouteInput(memberTokenRevokeUseCaseInput{MemberID: body.MemberID, TokenID: body.TokenID})
}

func decodeMemberTokenRevokeAPI(r *http.Request) (json.RawMessage, error) {
	if err := noQuery(r); err != nil {
		return nil, err
	}
	memberID, _ := ident.ParseMemberID(r.PathValue("memberId"))
	tokenID, _ := ident.ParseAPITokenID(r.PathValue("tokenId"))
	return marshalRouteInput(memberTokenRevokeUseCaseInput{MemberID: int64(memberID), TokenID: int64(tokenID)})
}

func decodeWorkspaceTokensListUI(*http.Request) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}

func decodeWorkspaceTokensListAPI(r *http.Request) (json.RawMessage, error) {
	if err := noQuery(r); err != nil {
		return nil, err
	}
	return json.RawMessage(`{}`), nil
}

func decodeWorkspaceTokenCreateUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		Name      string   `json:"name"`
		Scopes    []string `json:"scopes"`
		ExpiresAt *string  `json:"expiresAt"`
	}
	if err := decodeStrictBody(r, &body); err != nil {
		return nil, err
	}
	expires := ""
	if body.ExpiresAt != nil {
		expires = strings.TrimSpace(*body.ExpiresAt)
	}
	return marshalRouteInput(tokenCreateUseCaseInput{Name: body.Name, Scopes: body.Scopes, ExpiresAt: expires})
}

func decodeWorkspaceTokenCreateAPI(r *http.Request) (json.RawMessage, error) {
	if err := noQuery(r); err != nil {
		return nil, err
	}
	var body struct {
		Name      string             `json:"name"`
		Scopes    []ident.Permission `json:"scopes"`
		ExpiresAt *time.Time         `json:"expiresAt"`
	}
	if err := decodeLooseBody(r, &body); err != nil {
		return nil, err
	}
	input := tokenCreateUseCaseInput{Name: body.Name, Scopes: permissionStringsOf(body.Scopes)}
	if body.ExpiresAt != nil {
		input.ExpiresAt = body.ExpiresAt.UTC().Format(time.RFC3339)
	}
	return marshalRouteInput(input)
}

func decodeWorkspaceTokenUpdateAPI(r *http.Request) (json.RawMessage, error) {
	if err := noQuery(r); err != nil {
		return nil, err
	}
	tokenID, _ := ident.ParseAPITokenID(r.PathValue("tokenId"))
	var body struct {
		Scopes []ident.Permission `json:"scopes"`
	}
	if err := decodeLooseBody(r, &body); err != nil {
		return nil, err
	}
	return marshalRouteInput(tokenUpdateUseCaseInput{TokenID: tokenID.String(), Scopes: permissionStringsOf(body.Scopes)})
}

func decodeWorkspaceTokenRevokeUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		TokenID string `json:"tokenId"`
		Confirm bool   `json:"confirm"`
	}
	if err := decodeStrictBody(r, &body); err != nil {
		return nil, err
	}
	if _, err := ident.ParseAPITokenID(body.TokenID); err != nil {
		return nil, errors.New("the token was not found")
	}
	if !body.Confirm {
		return nil, errors.New("confirm is required")
	}
	return marshalRouteInput(tokenIDUseCaseInput{TokenID: body.TokenID})
}

func decodeWorkspaceTokenRevokeAPI(r *http.Request) (json.RawMessage, error) {
	if err := noQuery(r); err != nil {
		return nil, err
	}
	tokenID, _ := ident.ParseAPITokenID(r.PathValue("tokenId"))
	return marshalRouteInput(tokenIDUseCaseInput{TokenID: tokenID.String()})
}

// ---- provisioning ----

func decodeProvisioningCreateUI(r *http.Request) (json.RawMessage, error) {
	var body struct{}
	if err := decodeStrictBody(r, &body); err != nil {
		return nil, err
	}
	return json.RawMessage(`{}`), nil
}

func decodeProvisioningRevokeUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		Confirm bool `json:"confirm"`
	}
	if err := decodeStrictBody(r, &body); err != nil {
		return nil, err
	}
	if !body.Confirm {
		return nil, errors.New("confirm is required")
	}
	return json.RawMessage(`{}`), nil
}

func decodeProvisioningDefaultRoleUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		RoleID string `json:"roleId"`
	}
	if err := decodeStrictBody(r, &body); err != nil {
		return nil, err
	}
	return marshalRouteInput(provisioningDefaultRoleUseCaseInput{RoleID: strings.TrimSpace(body.RoleID)})
}

func decodeSCIMTokenAPI(r *http.Request) (json.RawMessage, error) {
	if err := noQuery(r); err != nil {
		return nil, err
	}
	return json.RawMessage(`{}`), nil
}

// ---- ownership ----

func (c *routeCodec) decodeOwnershipContextUI(r *http.Request) (json.RawMessage, error) {
	input := ownershipContextUseCaseInput{}
	if session, _, err := c.sessionForRequest(r); err == nil {
		input.AuthMethod = session.AuthMethod
	}
	if _, err := r.Cookie("ownership_reauth"); err == nil {
		input.ProofReady = true
	}
	return marshalRouteInput(input)
}

func (c *routeCodec) decodeOwnershipMutationUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		Confirm  bool   `json:"confirm"`
		MemberID int64  `json:"memberId"`
		Password string `json:"password"`
	}
	if err := decodeLooseBody(r, &body); err != nil {
		return nil, err
	}
	if !body.Confirm {
		return nil, errors.New("confirm is required")
	}
	if body.MemberID < 0 {
		return nil, errors.New("the request body is invalid")
	}
	input := ownershipMutationUseCaseInput{MemberID: body.MemberID, Password: body.Password}
	if secret, ok := parseSessionCookie(r); ok {
		input.SessionSecret = secret
	}
	if proof, err := r.Cookie("ownership_reauth"); err == nil && proof.Value != "" {
		input.OIDCProof = proof.Value
	}
	return marshalRouteInput(input)
}

func (c *routeCodec) decodeTransferOwnershipAPI(r *http.Request) (json.RawMessage, error) {
	if err := noQuery(r); err != nil {
		return nil, err
	}
	var body struct {
		MemberID   string `json:"memberId"`
		Credential string `json:"credential"`
	}
	if err := decodeLooseBody(r, &body); err != nil {
		return nil, err
	}
	memberID, err := ident.ParseMemberID(body.MemberID)
	if err != nil {
		return nil, errors.New("invalid owner")
	}
	input := ownershipMutationUseCaseInput{MemberID: int64(memberID)}
	if header := r.Header.Get("Authorization"); strings.HasPrefix(header, "Bearer ") {
		input.APIToken = strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	}
	if secret, ok := parseSessionCookie(r); ok {
		input.SessionSecret = secret
		if session, err := c.service.AuthenticateSession(r.Context(), secret); err == nil && session.AuthMethod == "oidc" {
			input.OIDCProof = body.Credential
		} else {
			input.Password = body.Credential
		}
	}
	return marshalRouteInput(input)
}

// ---- account ----

func (c *routeCodec) sessionIDFor(r *http.Request) (string, error) {
	session, _, err := c.sessionForRequest(r)
	if err != nil {
		return "", ident.ErrForbidden
	}
	return session.ID, nil
}

func decodeAccountProfileGetUI(*http.Request) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}

func decodeAccountProfileUpdateUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		DisplayName string `json:"displayName"`
		Locale      string `json:"locale"`
		Timezone    string `json:"timezone"`
		Theme       string `json:"theme"`
	}
	if err := decodeLooseBody(r, &body); err != nil {
		return nil, err
	}
	return marshalRouteInput(accountProfileUseCaseInput{
		DisplayName: body.DisplayName, Locale: body.Locale, Timezone: body.Timezone, Theme: body.Theme,
	})
}

func decodeAccountLocaleUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		Locale string `json:"locale"`
	}
	if err := decodeLooseBody(r, &body); err != nil {
		return nil, err
	}
	return marshalRouteInput(struct {
		Locale string `json:"locale"`
	}{Locale: body.Locale})
}

func decodeAccountNotificationUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		NotificationType string `json:"notificationType"`
		Enabled          *bool  `json:"enabled"`
	}
	if err := decodeLooseBody(r, &body); err != nil {
		return nil, err
	}
	if body.Enabled == nil {
		return nil, errors.New("enabled is required")
	}
	switch body.NotificationType {
	case "security", "workspace", "system":
	default:
		return nil, errors.New("the notification preference is invalid")
	}
	return marshalRouteInput(accountNotificationUseCaseInput{NotificationType: body.NotificationType, Enabled: body.Enabled})
}

func decodeAccountSecurityGetUI(*http.Request) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}

func (c *routeCodec) decodeAccountPasswordUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		Password string `json:"password"`
	}
	if err := decodeLooseBody(r, &body); err != nil {
		return nil, err
	}
	sessionID, err := c.sessionIDFor(r)
	if err != nil {
		return nil, err
	}
	return marshalRouteInput(accountPasswordUseCaseInput{SessionID: sessionID, Password: body.Password})
}

func (c *routeCodec) decodeAccountTOTPRemoveUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		Password string `json:"password"`
		Confirm  bool   `json:"confirm"`
	}
	if err := decodeLooseBody(r, &body); err != nil {
		return nil, err
	}
	if !body.Confirm {
		return nil, errors.New("confirm is required")
	}
	sessionID, err := c.sessionIDFor(r)
	if err != nil {
		return nil, err
	}
	return marshalRouteInput(accountPasswordUseCaseInput{SessionID: sessionID, Password: body.Password})
}

func (c *routeCodec) decodeAccountTOTPCompleteUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		Challenge string `json:"challenge"`
		Code      string `json:"code"`
	}
	if err := decodeLooseBody(r, &body); err != nil {
		return nil, err
	}
	sessionID, err := c.sessionIDFor(r)
	if err != nil {
		return nil, err
	}
	return marshalRouteInput(accountTOTPCompleteUseCaseInput{SessionID: sessionID, Challenge: body.Challenge, Code: body.Code})
}

func (c *routeCodec) decodeAccountPasskeyCompleteUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		Challenge   string          `json:"challenge"`
		Name        string          `json:"name"`
		Attestation json.RawMessage `json:"attestation"`
	}
	if err := decodeLooseBody(r, &body); err != nil {
		return nil, err
	}
	if body.Challenge == "" || len(body.Attestation) == 0 {
		return nil, errors.New("the request body is invalid")
	}
	sessionID, err := c.sessionIDFor(r)
	if err != nil {
		return nil, err
	}
	return marshalRouteInput(accountPasskeyCompleteUseCaseInput{
		SessionID: sessionID, Challenge: body.Challenge, Name: body.Name, Attestation: body.Attestation,
	})
}

func (c *routeCodec) decodeAccountPasskeyRemoveUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		PasskeyID string `json:"passkeyId"`
		Password  string `json:"password"`
		Confirm   bool   `json:"confirm"`
	}
	if err := decodeLooseBody(r, &body); err != nil {
		return nil, err
	}
	if !body.Confirm {
		return nil, errors.New("confirm is required")
	}
	sessionID, err := c.sessionIDFor(r)
	if err != nil {
		return nil, err
	}
	return marshalRouteInput(accountPasskeyRemoveUseCaseInput{
		SessionID: sessionID, PasskeyID: body.PasskeyID, Password: body.Password,
	})
}

func (c *routeCodec) decodeAccountSessionsListUI(r *http.Request) (json.RawMessage, error) {
	sessionID, err := c.sessionIDFor(r)
	if err != nil {
		return nil, err
	}
	return marshalRouteInput(accountSessionUseCaseInput{SessionID: sessionID})
}

func (c *routeCodec) decodeAccountSessionRevokeUI(r *http.Request) (json.RawMessage, error) {
	currentSessionID, err := c.sessionIDFor(r)
	if err != nil {
		return nil, err
	}
	target := r.PathValue("sessionId")
	if target == "" {
		return nil, errors.New("sessionId is required")
	}
	return marshalRouteInput(accountSessionRevokeUseCaseInput{SessionID: target, CurrentSessionID: currentSessionID})
}

// ---- invitation token flows ----

func decodeInvitationProofCheckUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		Token string `json:"token"`
	}
	if err := decodeStrictBody(r, &body); err != nil {
		return nil, err
	}
	if body.Token == "" {
		return nil, errors.New("token is required")
	}
	return marshalRouteInput(struct {
		Token string `json:"token"`
	}{Token: body.Token})
}

func decodeInvitationProofCompleteUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := decodeStrictBody(r, &body); err != nil {
		return nil, err
	}
	if body.Token == "" || body.Password == "" {
		return nil, errors.New("token and password are required")
	}
	return marshalRouteInput(invitationProofCompleteUseCaseInput{Token: body.Token, Password: body.Password})
}

func decodeInvitationLandingCheckUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		Token string `json:"token"`
	}
	if err := decodeStrictBody(r, &body); err != nil {
		return nil, err
	}
	if body.Token == "" {
		return nil, errors.New("token is required")
	}
	input := invitationLandingCheckUseCaseInput{Token: body.Token}
	if secret, ok := singleCookieSecret(r); ok {
		input.SessionSecret = secret
	}
	return marshalRouteInput(input)
}

func decodeInvitationContinueBeginUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		Token string `json:"token"`
	}
	if err := decodeStrictBody(r, &body); err != nil {
		return nil, err
	}
	if body.Token == "" {
		return nil, errors.New("token is required")
	}
	input := invitationContinuationBeginUseCaseInput{Token: body.Token}
	if secret, ok := singleCookieSecret(r); ok {
		input.SessionSecret = secret
	}
	input.CSRFSecret = r.Header.Get("X-CSRF-Token")
	return marshalRouteInput(input)
}

func decodeInvitationContinueCheckUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		HandoffToken   string `json:"handoffToken"`
		HandoffBinding string `json:"handoffBinding"`
	}
	if err := decodeStrictBody(r, &body); err != nil {
		return nil, err
	}
	input := invitationContinuationCheckUseCaseInput{
		HandoffToken: body.HandoffToken, HandoffBinding: body.HandoffBinding,
	}
	if secret, ok := singleCookieSecret(r); ok {
		input.SessionSecret = secret
	}
	return marshalRouteInput(input)
}

func decodeInvitationContinueAcceptUI(r *http.Request) (json.RawMessage, error) {
	var body struct {
		HandoffToken   string `json:"handoffToken"`
		HandoffBinding string `json:"handoffBinding"`
	}
	if err := decodeStrictBody(r, &body); err != nil {
		return nil, err
	}
	input := invitationContinuationAcceptUseCaseInput{
		HandoffToken: body.HandoffToken, HandoffBinding: body.HandoffBinding,
	}
	if secret, ok := singleCookieSecret(r); ok {
		input.SessionSecret = secret
	}
	input.CSRFSecret = r.Header.Get("X-CSRF-Token")
	return marshalRouteInput(input)
}
