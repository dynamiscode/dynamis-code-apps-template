package catalog

import (
	"errors"
	"net/http"

	appcatalog "example.com/dynamis-code/apps-template/internal/catalog"
	httpapi "example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/identity"
)

func (h *handler) createCatalog(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "catalog_entries:create")
	if !ok {
		return
	}
	var body struct {
		Name            string                   `json:"name"`
		DurationMinutes *int                     `json:"durationMinutes"`
		Prices          []appcatalog.PriceOption `json:"prices"`
	}
	if err := httpapi.DecodeJSON(request, &body); err != nil {
		h.BadJSON(writer, request, err)
		return
	}
	entry, err := h.catalog.Create(request.Context(), principal, workspaceID, body.Name, body.DurationMinutes, body.Prices)
	switch {
	case errors.Is(err, identity.ErrForbidden):
		httpapi.WriteProblem(writer, request, http.StatusForbidden, "forbidden", "Access is denied.")
	case errors.Is(err, appcatalog.ErrInvalidInput):
		httpapi.WriteProblem(writer, request, http.StatusUnprocessableEntity, "invalid-input", "Catalog entry is invalid.")
	case err != nil:
		h.Internal(writer, request)
	case entry.ID == 0:
		writer.WriteHeader(http.StatusNoContent)
	default:
		httpapi.WriteJSON(writer, http.StatusCreated, entry)
	}
}

func (h *handler) archiveCatalog(writer http.ResponseWriter, request *http.Request) {
	h.mutateCatalog(writer, request, true)
}
func (h *handler) unarchiveCatalog(writer http.ResponseWriter, request *http.Request) {
	h.mutateCatalog(writer, request, false)
}
func (h *handler) deleteCatalog(writer http.ResponseWriter, request *http.Request) {
	h.mutateCatalog(writer, request, false)
}

func (h *handler) mutateCatalog(writer http.ResponseWriter, request *http.Request, archived bool) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	permission := identity.Permission("catalog_entries:restore")
	if request.Method == http.MethodDelete {
		permission = ""
	} else if archived {
		permission = "catalog_entries:archive"
	}
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, permission)
	if !ok {
		return
	}
	entryID := appcatalog.ParseEntryID(request.PathValue("entryId"))
	var err error
	switch request.Method {
	case http.MethodDelete:
		err = h.catalog.Delete(request.Context(), principal, workspaceID, entryID)
	default:
		err = h.catalog.SetArchived(request.Context(), principal, workspaceID, entryID, archived)
	}
	switch {
	case errors.Is(err, identity.ErrForbidden):
		httpapi.WriteProblem(writer, request, http.StatusForbidden, "forbidden", "Access is denied.")
	case errors.Is(err, appcatalog.ErrNotFound):
		httpapi.WriteProblem(writer, request, http.StatusNotFound, "not-found", "Catalog entry not found.")
	case errors.Is(err, appcatalog.ErrInUse):
		httpapi.WriteProblem(writer, request, http.StatusConflict, "in-use", "Catalog entry is in use; archive it instead.")
	case err != nil:
		h.Internal(writer, request)
	default:
		writer.WriteHeader(http.StatusNoContent)
	}
}

func (h *handler) listCatalog(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "catalog_entries:read")
	if !ok {
		return
	}
	entries, err := h.catalog.List(request.Context(), principal, workspaceID, request.URL.Query().Get("includeArchived") == "true")
	if errors.Is(err, identity.ErrForbidden) {
		httpapi.WriteProblem(writer, request, http.StatusForbidden, "forbidden", "Access is denied.")
		return
	}
	if err != nil {
		h.Internal(writer, request)
		return
	}
	httpapi.WriteJSON(writer, http.StatusOK, entries)
}

func (h *handler) updateCatalog(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "catalog_entries:update")
	if !ok {
		return
	}
	ifMatch := request.Header.Get("If-Match")
	if ifMatch == "" {
		httpapi.WriteProblem(writer, request, http.StatusPreconditionRequired, "precondition-required", "If-Match is required.")
		return
	}
	revision, ok := parseETag(ifMatch)
	if !ok {
		httpapi.WriteProblem(writer, request, http.StatusPreconditionFailed, "precondition-failed", "The entity tag is invalid or stale.")
		return
	}
	var body struct {
		Name            string `json:"name"`
		DurationMinutes *int   `json:"durationMinutes"`
	}
	if err := httpapi.DecodeJSON(request, &body); err != nil {
		h.BadJSON(writer, request, err)
		return
	}
	err := h.catalog.Update(request.Context(), principal, workspaceID, appcatalog.ParseEntryID(request.PathValue("entryId")), body.Name, body.DurationMinutes, revision)
	h.catalogEditResult(writer, request, err)
}

func (h *handler) editCatalogPrice(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	permission := identity.Permission("prices:update")
	if request.Method == http.MethodDelete {
		permission = "prices:delete"
	}
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, permission)
	if !ok {
		return
	}
	entryID := appcatalog.ParseEntryID(request.PathValue("entryId"))
	priceID := appcatalog.ParsePriceID(request.PathValue("priceId"))
	var err error
	if request.Method == http.MethodDelete {
		err = h.catalog.DeletePrice(request.Context(), principal, workspaceID, entryID, priceID)
	} else {
		var option appcatalog.PriceOption
		if err := httpapi.DecodeJSON(request, &option); err != nil {
			h.BadJSON(writer, request, err)
			return
		}
		err = h.catalog.UpdatePrice(request.Context(), principal, workspaceID, entryID, priceID, option)
	}
	h.catalogEditResult(writer, request, err)
}

func (h *handler) catalogEditResult(writer http.ResponseWriter, request *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		httpapi.WriteProblem(writer, request, http.StatusForbidden, "forbidden", "Access is denied.")
	case errors.Is(err, appcatalog.ErrInvalidInput):
		httpapi.WriteProblem(writer, request, http.StatusUnprocessableEntity, "invalid-input", "Catalog entry or price is invalid.")
	case errors.Is(err, appcatalog.ErrNotFound):
		httpapi.WriteProblem(writer, request, http.StatusNotFound, "not-found", "Catalog entry or price not found.")
	case errors.Is(err, appcatalog.ErrConflict):
		httpapi.WriteProblem(writer, request, http.StatusPreconditionFailed, "precondition-failed", "The entity tag is invalid or stale.")
	case errors.Is(err, appcatalog.ErrLastPrice):
		httpapi.WriteProblem(writer, request, http.StatusConflict, "last-price", "Catalog entry must have at least one price.")
	case err != nil:
		h.Internal(writer, request)
	default:
		writer.WriteHeader(http.StatusNoContent)
	}
}

func (h *handler) createCatalogPrice(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "prices:create")
	if !ok {
		return
	}
	var option appcatalog.PriceOption
	if err := httpapi.DecodeJSON(request, &option); err != nil {
		h.BadJSON(writer, request, err)
		return
	}
	price, err := h.catalog.AddPrice(request.Context(), principal, workspaceID, request.PathValue("entryId"), option)
	switch {
	case errors.Is(err, identity.ErrForbidden):
		httpapi.WriteProblem(writer, request, http.StatusForbidden, "forbidden", "Access is denied.")
	case errors.Is(err, appcatalog.ErrInvalidInput):
		httpapi.WriteProblem(writer, request, http.StatusUnprocessableEntity, "invalid-input", "Catalog price is invalid.")
	case err != nil:
		h.Internal(writer, request)
	case price.ID == 0:
		writer.WriteHeader(http.StatusNoContent)
	default:
		httpapi.WriteJSON(writer, http.StatusCreated, price)
	}
}
