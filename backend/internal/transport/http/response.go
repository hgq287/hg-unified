package httptransport

import (
	"encoding/json"
	"net/http"

	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
)

type errorEnvelope struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	Details   map[string]string `json:"details,omitempty"`
	RequestID string            `json:"request_id"`
}

type dataEnvelope struct {
	Data any `json:"data"`
}

type paginationMeta struct {
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
	Total  int `json:"total"`
}

type paginatedEnvelope struct {
	Data       any            `json:"data"`
	Pagination paginationMeta `json:"pagination"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeData(w http.ResponseWriter, status int, data any) {
	writeJSON(w, status, dataEnvelope{Data: data})
}

func writePaginated(w http.ResponseWriter, data any, limit, offset, total int) {
	writeJSON(w, http.StatusOK, paginatedEnvelope{
		Data: data,
		Pagination: paginationMeta{
			Limit:  limit,
			Offset: offset,
			Total:  total,
		},
	})
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	reqID := RequestIDFromContext(r.Context())
	appErr, ok := apperr.As(err)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, errorEnvelope{
			Error: errorBody{
				Code:      string(apperr.KindInternal),
				Message:   "Something went wrong on the server.",
				RequestID: reqID,
			},
		})
		return
	}

	writeJSON(w, apperr.HTTPStatus(appErr.Kind), errorEnvelope{
		Error: errorBody{
			Code:      string(appErr.Kind),
			Message:   appErr.Message,
			Details:   appErr.Details,
			RequestID: reqID,
		},
	})
}

func decodeJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return apperr.BadRequest("Request body is required.")
	}
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return apperr.BadRequest("Request body must be valid JSON.")
	}
	return nil
}
