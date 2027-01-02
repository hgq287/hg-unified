package httptransport

import (
	"net/http"

	"github.com/hgq287/hg-unified/backend/internal/platform/apperr"
	uploaduc "github.com/hgq287/hg-unified/backend/internal/usecase/upload"
)

func (h *handlers) startUpload(w http.ResponseWriter, r *http.Request) {
	if h.uploads == nil {
		writeError(w, r, apperr.Unavailable("File uploads are not configured.", nil))
		return
	}
	var in uploaduc.StartUploadInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	out, err := h.uploads.StartUpload(r.Context(), TeamScopeFromContext(r.Context()), UserIDFromContext(r.Context()), in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, out)
}

func (h *handlers) completeUpload(w http.ResponseWriter, r *http.Request) {
	if h.uploads == nil {
		writeError(w, r, apperr.Unavailable("File uploads are not configured.", nil))
		return
	}
	ready, err := h.uploads.CompleteUpload(
		r.Context(),
		TeamScopeFromContext(r.Context()),
		UserIDFromContext(r.Context()),
		r.PathValue("id"),
	)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, ready)
}

func (h *handlers) getFileDownload(w http.ResponseWriter, r *http.Request) {
	if h.uploads == nil {
		writeError(w, r, apperr.Unavailable("File uploads are not configured.", nil))
		return
	}
	out, err := h.uploads.GetDownloadURL(r.Context(), TeamScopeFromContext(r.Context()), r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, out)
}

func (h *handlers) setMyAvatar(w http.ResponseWriter, r *http.Request) {
	var body struct {
		FileID string `json:"file_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	updated, err := h.users.SetAvatar(r.Context(), UserIDFromContext(r.Context()), body.FileID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, updated)
}

func (h *handlers) removeMyAvatar(w http.ResponseWriter, r *http.Request) {
	updated, err := h.users.RemoveAvatar(r.Context(), UserIDFromContext(r.Context()))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, updated)
}
