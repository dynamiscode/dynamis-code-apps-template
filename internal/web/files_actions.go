package web

import organisms "example.com/dynamis-code/apps-template/internal/web/components/organisms"

import (
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
)

// fileRowActions contains the actions available for a file row.
func fileRowActions(data viewmodel.PageData, row viewmodel.ListRow, canCopy bool) []organisms.ListAction {
	actions := []organisms.ListAction{
		{Label: data.T("ui.download"), Icon: "download", Href: data.CurrentPath + "/" + row.ID + "/content"},
		{Label: data.T("files.versions"), Href: data.CurrentPath + "/" + row.ID + "/versions"},
	}
	if canCopy {
		actions = append(actions, organisms.ListAction{Label: data.T("files.copy"), Href: data.CurrentPath + "/" + row.ID + "/copy"})
	}
	return actions
}
