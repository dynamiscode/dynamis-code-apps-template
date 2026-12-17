package managementinput

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

const (
	uiPrefix  = "/_internal/ui/v1"
	apiPrefix = "/api/v1"
)

func userMeta(id, title, description string, permissions []identity.Permission, risk usecases.Risk, classification usecases.ActionClassification, auditAction, recovery string, surfaces ...usecases.Surface) usecases.Meta {
	if len(surfaces) == 0 {
		surfaces = []usecases.Surface{usecases.SurfacePrivateUI, usecases.SurfaceAPI, usecases.SurfaceMCP}
	}
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions: permissions, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: risk, Classification: classification,
		AuditAction: auditAction, Recovery: recovery,
		SupportedSurfaces: surfaces, DefaultSurfaces: append([]usecases.Surface(nil), surfaces...),
	}
}

func readMeta(id, title, description string, permission identity.Permission, surfaces ...usecases.Surface) usecases.Meta {
	return userMeta(id, title, description, []identity.Permission{permission}, usecases.RiskRead, usecases.OrdinaryAction(), "", "", surfaces...)
}

func writeMeta(id, title, description string, permission identity.Permission, classification usecases.ActionClassification, auditAction, recovery string, surfaces ...usecases.Surface) usecases.Meta {
	return userMeta(id, title, description, []identity.Permission{permission}, usecases.RiskWrite, classification, auditAction, recovery, surfaces...)
}

func auditOf(ex usecases.Execution) identity.AuditContext {
	return identity.AuditContext{RequestID: ex.RequestID}
}

func routeInput(request *http.Request, pathParams ...string) (json.RawMessage, error) {
	raw, err := usecases.DefaultJSONRoute(request)
	if err != nil {
		return nil, err
	}
	var body map[string]json.RawMessage
	if len(strings.TrimSpace(string(raw))) > 0 {
		if err := json.Unmarshal(raw, &body); err != nil {
			return nil, err
		}
	}
	if body == nil {
		body = map[string]json.RawMessage{}
	}
	for _, name := range pathParams {
		if value := request.PathValue(name); value != "" {
			encoded, err := json.Marshal(value)
			if err != nil {
				return nil, err
			}
			body[name] = encoded
		}
	}
	return json.Marshal(body)
}

func invalidInput(format string, args ...any) error {
	return fmt.Errorf("%w: %s", usecases.ErrInvalidInput, fmt.Sprintf(format, args...))
}

// sessionInputDecoder decodes the legacy private UI path/body input and
// copies the session cookie into the use case input so recovery handlers can
// exchange it for a recovery principal inside the identity service.
func sessionInputDecoder(pathParams ...string) func(*http.Request) (json.RawMessage, error) {
	return func(request *http.Request) (json.RawMessage, error) {
		raw, err := routeInput(request, pathParams...)
		if err != nil {
			return nil, err
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(raw, &body); err != nil {
			return nil, err
		}
		if body == nil {
			body = map[string]json.RawMessage{}
		}
		secret := ""
		if cookie, err := request.Cookie("session"); err == nil {
			secret = cookie.Value
		}
		encoded, err := json.Marshal(secret)
		if err != nil {
			return nil, err
		}
		body["sessionSecret"] = encoded
		return json.Marshal(body)
	}
}

func forbidden(reason string) error {
	return fmt.Errorf("%w: %s", identity.ErrForbidden, reason)
}

func parseWorkspaceRef(raw string) identity.WorkspaceID {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	if value, err := strconv.ParseInt(raw, 10, 64); err == nil {
		if value > 0 {
			return identity.WorkspaceID(value)
		}
		return 0
	}
	if value, err := identity.ParseWorkspaceID(raw); err == nil {
		return value
	}
	return 0
}

func parseWorkspaceRefInput(raw string, field string) (identity.WorkspaceID, error) {
	value := parseWorkspaceRef(raw)
	if value == 0 {
		return 0, invalidInput("%s is invalid", field)
	}
	return value, nil
}

func workspaceReference(workspace identity.WorkspaceID, title string) *usecases.Reference {
	if workspace == 0 {
		return nil
	}
	return &usecases.Reference{
		Type: "workspace", ID: workspace.String(), Title: title, WorkspaceID: int64(workspace),
	}
}

func formatWorkspaceTime(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}

func formatInt64(value int64) string {
	return strconv.FormatInt(value, 10)
}

// privateUIProblem is the additive private UI problem contract implemented by
// management use cases that need field-level or route-specific errors.
type privateUIProblem struct {
	status int
	code   string
	detail string
	fields map[string]string
	cause  error
}

func (e privateUIProblem) Error() string {
	if e.cause != nil {
		return e.cause.Error()
	}
	return e.code + ": " + e.detail
}

func (e privateUIProblem) Unwrap() error { return e.cause }

func (e privateUIProblem) HTTPProblem() (int, string, string) {
	return e.status, e.code, e.detail
}

func (e privateUIProblem) HTTPProblemFields() map[string]string { return e.fields }

func privateUIBadRequest(code, detail string, fields map[string]string, cause error) error {
	return privateUIProblem{status: http.StatusBadRequest, code: code, detail: detail, fields: fields, cause: cause}
}

func privateUIUnprocessable(code, detail string, fields map[string]string, cause error) error {
	return privateUIProblem{status: http.StatusUnprocessableEntity, code: code, detail: detail, fields: fields, cause: cause}
}

func privateUIConflict(code, detail string, cause error) error {
	return privateUIProblem{status: http.StatusConflict, code: code, detail: detail, cause: cause}
}

func privateUIForbidden(code, detail string, cause error) error {
	return privateUIProblem{status: http.StatusForbidden, code: code, detail: detail, cause: cause}
}

func privateUINotEditable(cause error) error {
	return privateUIProblem{status: http.StatusForbidden, code: "limits-not-editable", detail: "Only the direct managing workspace can change these limits.", cause: cause}
}
