import { apiClient } from "@/shared/api/client";
import type {
  DataResponse,
  Team,
  TeamInvite,
  TeamMember,
  TeamMemberWithUser,
} from "@/shared/types/api";

export const teamsApi = {
  async list(): Promise<Team[]> {
    const res = await apiClient.request<DataResponse<Team[]>>("/v1/teams", {
      method: "GET",
      auth: true,
    });
    return res.data ?? [];
  },

  async create(input: { name: string; slug?: string }): Promise<Team> {
    const res = await apiClient.request<DataResponse<Team>>("/v1/teams", {
      method: "POST",
      body: input,
      auth: true,
    });
    return res.data;
  },

  async get(id: string): Promise<Team> {
    const res = await apiClient.request<DataResponse<Team>>(`/v1/teams/${encodeURIComponent(id)}`, {
      method: "GET",
      auth: true,
    });
    return res.data;
  },

  async update(id: string, input: { name?: string; slug?: string }): Promise<Team> {
    const res = await apiClient.request<DataResponse<Team>>(`/v1/teams/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body: input,
      auth: true,
    });
    return res.data;
  },

  async remove(id: string): Promise<void> {
    await apiClient.request<void>(`/v1/teams/${encodeURIComponent(id)}`, {
      method: "DELETE",
      auth: true,
    });
  },

  async listMembers(teamId: string): Promise<TeamMemberWithUser[]> {
    const res = await apiClient.request<DataResponse<TeamMemberWithUser[]>>(
      `/v1/teams/${encodeURIComponent(teamId)}/members`,
      {
        method: "GET",
        auth: true,
      }
    );
    return res.data ?? [];
  },

  async updateMemberRole(
    teamId: string,
    userId: string,
    role: "owner" | "admin" | "member"
  ): Promise<TeamMember> {
    const res = await apiClient.request<DataResponse<TeamMember>>(
      `/v1/teams/${encodeURIComponent(teamId)}/members/${encodeURIComponent(userId)}`,
      {
        method: "PATCH",
        body: { role },
        auth: true,
      }
    );
    return res.data;
  },

  async removeMember(teamId: string, userId: string): Promise<void> {
    await apiClient.request<void>(
      `/v1/teams/${encodeURIComponent(teamId)}/members/${encodeURIComponent(userId)}`,
      {
        method: "DELETE",
        auth: true,
      }
    );
  },

  async leave(teamId: string): Promise<void> {
    await apiClient.request<void>(`/v1/teams/${encodeURIComponent(teamId)}/leave`, {
      method: "POST",
      auth: true,
    });
  },

  async listInvites(teamId: string): Promise<TeamInvite[]> {
    const res = await apiClient.request<DataResponse<TeamInvite[]>>(
      `/v1/teams/${encodeURIComponent(teamId)}/invites`,
      {
        method: "GET",
        auth: true,
      }
    );
    return res.data ?? [];
  },

  async createInvite(
    teamId: string,
    input: { email: string; role: "owner" | "admin" | "member" }
  ): Promise<TeamInvite> {
    const res = await apiClient.request<DataResponse<TeamInvite>>(
      `/v1/teams/${encodeURIComponent(teamId)}/invites`,
      {
        method: "POST",
        body: input,
        auth: true,
      }
    );
    return res.data;
  },

  async revokeInvite(teamId: string, inviteId: string): Promise<void> {
    await apiClient.request<void>(
      `/v1/teams/${encodeURIComponent(teamId)}/invites/${encodeURIComponent(inviteId)}`,
      {
        method: "DELETE",
        auth: true,
      }
    );
  },

  async acceptInvite(token: string): Promise<Team> {
    const res = await apiClient.request<DataResponse<Team>>("/v1/invites/accept", {
      method: "POST",
      body: { token },
      auth: true,
    });
    return res.data;
  },
};
