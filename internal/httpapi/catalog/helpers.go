package catalog

import httpapi "example.com/dynamis-code/apps-template/internal/httpapi"

func parseETag(value string) (int64, bool) { return httpapi.ParseETag(value) }
