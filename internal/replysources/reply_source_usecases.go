package replysources

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

type replySourceView struct {
	ID            string `json:"id"`
	Kind          string `json:"kind"`
	Question      string `json:"question"`
	Answer        string `json:"answer"`
	EntryID       string `json:"entryId,omitempty"`
	PriceID       string `json:"priceId,omitempty"`
	Revision      int64  `json:"revision"`
	Status        string `json:"status"`
	Content       string `json:"content"`
	EntryRevision *int64 `json:"entryRevision,omitempty"`
	PriceRevision *int64 `json:"priceRevision,omitempty"`
}

func replySourceViewOf(source ReplySource) replySourceView {
	view := replySourceView{ID: id.EncodeKey(id.TypeReplySource, source.ID), Kind: source.Kind, Question: source.Question, Answer: source.Answer, Revision: source.Revision, Status: source.Status, Content: source.Content, EntryRevision: source.EntryRevision, PriceRevision: source.PriceRevision}
	if source.EntryID != nil {
		view.EntryID = id.EncodeKey(id.TypeCatalogEntry, *source.EntryID)
	}
	if source.PriceID != nil {
		view.PriceID = id.EncodeKey(id.TypeCatalogPrice, *source.PriceID)
	}
	return view
}

type replySourceCommand struct {
	Action        string `json:"action"`
	ID            string `json:"id,omitempty"`
	Kind          string `json:"kind,omitempty"`
	Question      string `json:"question,omitempty"`
	Answer        string `json:"answer,omitempty"`
	EntryID       string `json:"entryId,omitempty"`
	PriceID       string `json:"priceId,omitempty"`
	Revision      int64  `json:"revision,omitempty"`
	Content       string `json:"content,omitempty"`
	EntryRevision *int64 `json:"entryRevision,omitempty"`
	PriceRevision *int64 `json:"priceRevision,omitempty"`
}

type replySourceConflictProblem struct{ error }

func (problem replySourceConflictProblem) Unwrap() error { return problem.error }

func (replySourceConflictProblem) HTTPProblem() (int, string, string) {
	return http.StatusConflict, "reply-source-changed", "The source changed. Review the current version before retrying."
}

func replySourceError(err error) error {
	if errors.Is(err, ErrReplySourceConflict) {
		return replySourceConflictProblem{fmt.Errorf("%w: %w", workspacetools.ErrPreconditionFailed, err)}
	}
	if errors.Is(err, ErrInvalidInput) {
		return fmt.Errorf("%w: %w", usecases.ErrInvalidInput, err)
	}
	if errors.Is(err, ErrNotFound) {
		return identity.ErrForbidden
	}
	return err
}

func (s *Service) UseCases() ([]*usecases.Descriptor, error) {
	meta := func(name, title string, risk usecases.Risk) usecases.Meta {
		return usecases.Meta{ID: name, Version: "v1", Title: title, Description: title, Permissions: []identity.Permission{identity.WorkspaceUpdate}, PrincipalKinds: usecases.UserPrincipalKinds(), Risk: risk, Classification: usecases.OrdinaryAction(), Scope: usecases.ScopeWorkspace, SupportedSurfaces: []usecases.Surface{usecases.SurfacePrivateUI}, DefaultSurfaces: []usecases.Surface{usecases.SurfacePrivateUI}}
	}
	path := "/_internal/ui/v1/workspaces/{workspaceId}/settings/reply-sources"
	list, err := usecases.Define(meta("reply_sources_list_v1", "List reply sources", usecases.RiskRead), func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[[]replySourceView], error) {
		sources, err := s.ListReplySources(ctx, ex.Actor, ex.WorkspaceID)
		if err != nil {
			return usecases.Reply[[]replySourceView]{}, replySourceError(err)
		}
		views := make([]replySourceView, 0, len(sources))
		for _, source := range sources {
			views = append(views, replySourceViewOf(source))
		}
		return usecases.Reply[[]replySourceView]{Data: views, Summary: "Listed reply sources."}, nil
	}, usecases.WithRoute(usecases.RouteBinding{Surface: usecases.SurfacePrivateUI, Method: http.MethodGet, Path: path, DecodeRequest: usecases.DefaultJSONRoute}))
	if err != nil {
		return nil, err
	}
	command, err := usecases.Define(meta("reply_sources_change_v1", "Change reply source", usecases.RiskWrite), func(ctx context.Context, ex usecases.Execution, input replySourceCommand) (usecases.Reply[replySourceView], error) {
		var key int64
		if input.ID != "" {
			var err error
			key, err = id.DecodeKey(id.TypeReplySource, input.ID)
			if err != nil {
				return usecases.Reply[replySourceView]{}, usecases.ErrInvalidInput
			}
		}
		switch input.Action {
		case "save":
			value := ReplySourceInput{Kind: input.Kind, Question: input.Question, Answer: input.Answer}
			if input.EntryID != "" {
				key, err := id.DecodeKey(id.TypeCatalogEntry, input.EntryID)
				if err != nil || key <= 0 {
					return usecases.Reply[replySourceView]{}, usecases.ErrInvalidInput
				}
				value.EntryID = &key
			}
			if input.PriceID != "" {
				key, err := id.DecodeKey(id.TypeCatalogPrice, input.PriceID)
				if err != nil || key <= 0 {
					return usecases.Reply[replySourceView]{}, usecases.ErrInvalidInput
				}
				value.PriceID = &key
			}
			var err error
			key, err = s.SaveReplySource(ctx, ex.Actor, ex.WorkspaceID, key, input.Revision, value)
			if err != nil {
				return usecases.Reply[replySourceView]{}, replySourceError(err)
			}
		case "approve":
			if key == 0 {
				return usecases.Reply[replySourceView]{}, usecases.ErrInvalidInput
			}
			preview := ReplySource{ID: key, Revision: input.Revision, Content: input.Content, EntryRevision: input.EntryRevision, PriceRevision: input.PriceRevision}
			if err := s.ApproveReplySource(ctx, ex.Actor, ex.WorkspaceID, preview); err != nil {
				return usecases.Reply[replySourceView]{}, replySourceError(err)
			}
		case "archive":
			if key == 0 {
				return usecases.Reply[replySourceView]{}, usecases.ErrInvalidInput
			}
			if err := s.ArchiveReplySource(ctx, ex.Actor, ex.WorkspaceID, key, input.Revision); err != nil {
				return usecases.Reply[replySourceView]{}, replySourceError(err)
			}
		default:
			return usecases.Reply[replySourceView]{}, usecases.ErrInvalidInput
		}
		source, err := s.PreviewReplySource(ctx, ex.Actor, ex.WorkspaceID, key)
		if err != nil {
			return usecases.Reply[replySourceView]{}, replySourceError(err)
		}
		return usecases.Reply[replySourceView]{Data: replySourceViewOf(source), Summary: "Changed reply source."}, nil
	}, usecases.WithRoute(usecases.RouteBinding{Surface: usecases.SurfacePrivateUI, Method: http.MethodPost, Path: path, DecodeRequest: usecases.DefaultJSONRoute}))
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{list, command}, nil
}
