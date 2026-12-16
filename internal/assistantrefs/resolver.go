// Package assistantrefs is the capability-neutral core for assistant reference
// resolution. Capability services register record and list handlers; resolution
// only invokes a registered handler for the current workspace and principal,
// and missing or failing handlers collapse to safe unavailable results.
package assistantrefs

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/identity"
)

const (
	KindRecord = "record"
	KindList   = "list"

	TypeClient       = "client"
	TypeEngagement   = "engagement"
	TypeFile         = "file"
	TypeClients      = "clients"
	TypeEngagements  = "engagements"
	TypeFiles        = "files"
	TypeTransactions = "transactions"
)

type Reference struct {
	Kind  string
	Type  string
	ID    string
	Query string
}

type Resolved struct {
	Kind      string
	Type      string
	Available bool
	Label     string
	Summary   string
	Query     string
	Context   json.RawMessage
}

type RecordHandler func(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, id string) (label, summary string, context json.RawMessage, available bool)

type ListHandler func(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, values url.Values) (label, summary, query string, context json.RawMessage, available bool)

type Resolver struct {
	records map[string]RecordHandler
	lists   map[string]ListHandler
}

func NewResolver() *Resolver {
	return &Resolver{records: map[string]RecordHandler{}, lists: map[string]ListHandler{}}
}

func (r *Resolver) RegisterRecord(typ string, handler RecordHandler) {
	if r == nil || handler == nil {
		return
	}
	if r.records == nil {
		r.records = map[string]RecordHandler{}
	}
	r.records[typ] = handler
}

func (r *Resolver) RegisterList(typ string, handler ListHandler) {
	if r == nil || handler == nil {
		return
	}
	if r.lists == nil {
		r.lists = map[string]ListHandler{}
	}
	r.lists[typ] = handler
}

func (r *Resolver) Resolve(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, refs []Reference) ([]Resolved, error) {
	out := make([]Resolved, 0, len(refs))
	for _, ref := range refs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		out = append(out, r.resolveOne(ctx, actor, workspaceID, ref))
	}
	return out, nil
}

func unavailable(ref Reference) Resolved {
	return Resolved{Kind: ref.Kind, Type: ref.Type}
}

// Truncate bounds a display value for reference labels.
func Truncate(value string, max int) string {
	value = strings.TrimSpace(value)
	if utf8.RuneCountInString(value) <= max {
		return value
	}
	return string([]rune(value)[:max]) + "…"
}

// MatchSummary describes the count of all matching authorized records.
func MatchSummary(total int, singular, plural string) string {
	if total == 0 {
		return "No matching " + plural
	}
	if total == 1 {
		return "1 matching " + singular
	}
	return fmt.Sprintf("%d matching %s", total, plural)
}

func (r *Resolver) resolveOne(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, ref Reference) Resolved {
	if r == nil {
		return unavailable(ref)
	}
	switch ref.Kind {
	case KindRecord:
		handler, ok := r.records[ref.Type]
		if !ok {
			return unavailable(ref)
		}
		label, summary, contextJSON, available := handler(ctx, actor, workspaceID, ref.ID)
		if !available {
			return unavailable(ref)
		}
		return Resolved{Kind: ref.Kind, Type: ref.Type, Available: true, Label: label, Summary: summary, Context: contextJSON}
	case KindList:
		handler, ok := r.lists[ref.Type]
		if !ok {
			return unavailable(ref)
		}
		values, err := url.ParseQuery(ref.Query)
		if err != nil {
			return unavailable(ref)
		}
		label, summary, query, contextJSON, available := handler(ctx, actor, workspaceID, values)
		if !available {
			return unavailable(ref)
		}
		return Resolved{Kind: ref.Kind, Type: ref.Type, Available: true, Label: label, Summary: summary, Query: query, Context: contextJSON}
	default:
		return unavailable(ref)
	}
}
