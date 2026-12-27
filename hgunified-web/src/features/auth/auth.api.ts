import { apiClient } from "@/shared/api/client";
import type { AuthPayload, DataResponse, User } from "@/shared/types/api";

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

  async signOut(refreshToken: string): Promise<void> {
    await apiClient.request<void>("/v1/auth/signout", {
      method: "POST",
      body: { refresh_token: refreshToken },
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
