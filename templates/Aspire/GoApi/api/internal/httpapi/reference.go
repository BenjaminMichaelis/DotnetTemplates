package httpapi

import (
	_ "embed"
	"log/slog"
	"net/http"
)

// APIReferencePath is where the interactive API reference is served, the same path
// as MapScalarApiReference in the .NET templates.
const APIReferencePath = "/scalar"

// apiReferencePage loads Scalar (https://scalar.com) from jsDelivr and points it at
// /openapi.json. The script is pinned to one version and checked against its
// integrity hash; see the README for how to update it.
//
//go:embed reference.html
var apiReferencePage []byte

// RegisterAPIReference serves the interactive API reference at /scalar.
// Turn it on only for development (API_REFERENCE=true): the page loads its script
// from a public CDN.
func RegisterAPIReference(mux *http.ServeMux, logger *slog.Logger) {
	mux.HandleFunc("GET "+APIReferencePath, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		if _, err := w.Write(apiReferencePage); err != nil {
			logger.WarnContext(r.Context(), "writing API reference failed", slog.Any("error", err))
		}
	})
}
