package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"go.opentelemetry.io/otel/propagation"
)

const problemContentType = "application/problem+json"

// newProblem builds an RFC 9457 problem details body.
// The type is "about:blank", which means the HTTP status explains the problem.
// When the request is traced, traceId holds its W3C traceparent, the same value
// ASP.NET Core's problem details use, so an error can be found in the dashboard.
func newProblem(ctx context.Context, status int, detail string) Problem {
	problem := Problem{
		Type:   "about:blank",
		Title:  http.StatusText(status),
		Status: status,
	}
	if detail != "" {
		problem.Detail = &detail
	}

	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	if traceparent := carrier.Get("traceparent"); traceparent != "" {
		problem.TraceID = &traceparent
	}

	return problem
}

// writeProblem writes a problem details response outside the generated handlers,
// for example when a request cannot be decoded or validated.
func writeProblem(w http.ResponseWriter, r *http.Request, logger *slog.Logger, status int, detail string) {
	problem := newProblem(r.Context(), status, detail)
	instance := r.URL.Path
	problem.Instance = &instance

	w.Header().Set("Content-Type", problemContentType)
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(problem); err != nil {
		logger.WarnContext(r.Context(), "writing problem response failed", slog.Any("error", err))
	}
}

// requestProblem turns an error about a rejected request into a status and a
// detail message. The message never repeats the caller's input, which could be
// large or sensitive.
func requestProblem(err error) (int, string) {
	if maxBytesErr, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return http.StatusRequestEntityTooLarge,
			fmt.Sprintf("The request body is larger than %d bytes.", maxBytesErr.Limit)
	}

	if requestErr, ok := errors.AsType[*openapi3filter.RequestError](err); ok && requestErr.Parameter != nil {
		return http.StatusBadRequest,
			fmt.Sprintf("The %s parameter %q is not valid.", requestErr.Parameter.In, requestErr.Parameter.Name)
	}

	if paramErr, ok := errors.AsType[*InvalidParamFormatError](err); ok {
		return http.StatusBadRequest, fmt.Sprintf("The parameter %q is not valid.", paramErr.ParamName)
	}

	if schemaErr, ok := errors.AsType[*openapi3.SchemaError](err); ok {
		pointer := "/" + strings.Join(schemaErr.JSONPointer(), "/")
		if schemaErr.SchemaField == "properties" {
			// The reason would quote the unknown property's name, which the caller chose.
			return http.StatusBadRequest, pointer + ": unknown properties are not allowed"
		}
		// For example: "/title: minimum string length is 1".
		return http.StatusBadRequest, pointer + ": " + schemaErr.Reason
	}

	return http.StatusBadRequest, "The request is not valid."
}
