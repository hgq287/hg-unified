package httptransport

import (
	"net/http"

	teamuc "github.com/hgq287/hg-unified/backend/internal/usecase/team"
)

func (h *handlers) listTeams(w http.ResponseWriter, r *http.Request) {
	teams, err := h.teams.ListMyTeams(r.Context(), UserIDFromContext(r.Context()))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, teams)
}

func (h *handlers) createTeam(w http.ResponseWriter, r *http.Request) {
	var in teamuc.CreateTeamInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	created, err := h.teams.CreateTeam(r.Context(), UserIDFromContext(r.Context()), in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, created)
}

func (h *handlers) getTeam(w http.ResponseWriter, r *http.Request) {
	t, err := h.teams.GetTeam(r.Context(), UserIDFromContext(r.Context()), r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, t)
}

func (h *handlers) updateTeam(w http.ResponseWriter, r *http.Request) {
	var in teamuc.UpdateTeamInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	updated, err := h.teams.UpdateTeam(r.Context(), UserIDFromContext(r.Context()), r.PathValue("id"), in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, updated)
}

func (h *handlers) deleteTeam(w http.ResponseWriter, r *http.Request) {
	if err := h.teams.DeleteTeam(r.Context(), UserIDFromContext(r.Context()), r.PathValue("id")); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) listTeamMembers(w http.ResponseWriter, r *http.Request) {
	members, err := h.teams.ListMembers(r.Context(), UserIDFromContext(r.Context()), r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, members)
}

func (h *handlers) updateTeamMemberRole(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Role string `json:"role"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	updated, err := h.teams.UpdateMemberRole(
		r.Context(),
		UserIDFromContext(r.Context()),
		r.PathValue("id"),
		r.PathValue("userId"),
		body.Role,
	)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, updated)
}

func (h *handlers) removeTeamMember(w http.ResponseWriter, r *http.Request) {
	if err := h.teams.RemoveMember(
		r.Context(),
		UserIDFromContext(r.Context()),
		r.PathValue("id"),
		r.PathValue("userId"),
	); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) leaveTeam(w http.ResponseWriter, r *http.Request) {
	if err := h.teams.LeaveTeam(r.Context(), UserIDFromContext(r.Context()), r.PathValue("id")); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) listTeamInvites(w http.ResponseWriter, r *http.Request) {
	invites, err := h.teams.ListInvites(r.Context(), UserIDFromContext(r.Context()), r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, invites)
}

func (h *handlers) createTeamInvite(w http.ResponseWriter, r *http.Request) {
	var in teamuc.CreateInviteInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	created, err := h.teams.CreateInvite(r.Context(), UserIDFromContext(r.Context()), r.PathValue("id"), in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, created)
}

func (h *handlers) revokeTeamInvite(w http.ResponseWriter, r *http.Request) {
	if err := h.teams.RevokeInvite(
		r.Context(),
		UserIDFromContext(r.Context()),
		r.PathValue("id"),
		r.PathValue("inviteId"),
	); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) acceptTeamInvite(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	joined, err := h.teams.AcceptInvite(r.Context(), UserIDFromContext(r.Context()), body.Token)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, joined)
}
