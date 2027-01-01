import { apiClient } from "@/shared/api/client";
import { appConfig } from "@/shared/config/env";
import type { AuthPayload, DataResponse, Session, User } from "@/shared/types/api";

export interface SignUpInput {
  email: string;
  password: string;
  name: string;
}

export interface SignInInput {
  email: string;
  password: string;
}

export const authApi = {
  async signUp(input: SignUpInput): Promise<AuthPayload> {
    const res = await apiClient.request<DataResponse<AuthPayload>>("/v1/auth/signup", {
      method: "POST",
      body: input,
    });
    return res.data;
  },

  async signIn(input: SignInInput): Promise<AuthPayload> {
    const res = await apiClient.request<DataResponse<AuthPayload>>("/v1/auth/signin", {
      method: "POST",
      body: input,
    });
    return res.data;
  },

  async signOut(): Promise<void> {
    await apiClient.request<void>("/v1/auth/signout", {
      method: "POST",
      csrf: true,
    });
  },

  async forgotPassword(email: string): Promise<string> {
    const res = await apiClient.request<DataResponse<{ message: string }>>(
      "/v1/auth/password/forgot",
      {
        method: "POST",
        body: { email },
      }
    );
    return res.data.message;
  },

  async resetPassword(token: string, password: string): Promise<string> {
    const res = await apiClient.request<DataResponse<{ message: string }>>(
      "/v1/auth/password/reset",
      {
        method: "POST",
        body: { token, password },
      }
    );
    return res.data.message;
  },

  async verifyEmail(token: string): Promise<User> {
    const res = await apiClient.request<DataResponse<User>>("/v1/auth/email/verify", {
      method: "POST",
      body: { token },
    });
    return res.data;
  },

  async resendVerificationEmail(): Promise<string> {
    const res = await apiClient.request<DataResponse<{ message: string }>>(
      "/v1/auth/email/resend",
      {
        method: "POST",
        auth: true,
      }
    );
    return res.data.message;
  },

  async listProviders(): Promise<string[]> {
    const res = await apiClient.request<DataResponse<{ providers: string[] }>>(
      "/v1/auth/providers",
      {
        method: "GET",
      }
    );
    return res.data.providers ?? [];
  },

  socialStartUrl(provider: string): string {
    const base = appConfig.apiBaseUrl.replace(/\/+$/, "");
    return `${base}/v1/auth/oauth/${encodeURIComponent(provider)}/start`;
  },

  async listSessions(): Promise<Session[]> {
    const res = await apiClient.request<DataResponse<Session[]>>("/v1/auth/sessions", {
      method: "GET",
      auth: true,
    });
    return res.data ?? [];
  },

  async revokeSession(id: string): Promise<void> {
    await apiClient.request<void>(`/v1/auth/sessions/${encodeURIComponent(id)}`, {
      method: "DELETE",
      auth: true,
    });
  },

  async revokeOtherSessions(): Promise<void> {
    await apiClient.request<void>("/v1/auth/sessions/revoke-others", {
      method: "POST",
      auth: true,
    });
  },

  async getMe(): Promise<User> {
    const res = await apiClient.request<DataResponse<User>>("/v1/users/me", {
      method: "GET",
      auth: true,
    });
    return res.data;
  },

  async updateMe(input: { name?: string; email?: string }): Promise<User> {
    const res = await apiClient.request<DataResponse<User>>("/v1/users/me", {
      method: "PUT",
      body: input,
      auth: true,
    });
    return res.data;
  },
};
