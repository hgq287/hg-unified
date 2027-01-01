import { apiClient } from "@/shared/api/client";
import type { DataResponse, PaginatedResponse, Post } from "@/shared/types/api";

export interface PostListParams {
  limit?: number;
  offset?: number;
  published?: boolean;
  search?: string;
}

export interface CreatePostInput {
  title: string;
  content: string;
  published: boolean;
}

export interface UpdatePostInput {
  title?: string;
  content?: string;
  published?: boolean;
}

function buildQuery(params: PostListParams = {}): string {
  const qs = new URLSearchParams();
  if (params.limit !== undefined) qs.set("limit", String(params.limit));
  if (params.offset !== undefined) qs.set("offset", String(params.offset));
  if (params.published !== undefined) qs.set("published", String(params.published));
  if (params.search?.trim()) qs.set("search", params.search.trim());
  return qs.toString() ? `?${qs.toString()}` : "";
}

export const postsApi = {
  async list(params: PostListParams = {}): Promise<PaginatedResponse<Post>> {
    return apiClient.request<PaginatedResponse<Post>>(`/v1/posts${buildQuery(params)}`);
  },

  async listMine(params: PostListParams = {}): Promise<PaginatedResponse<Post>> {
    return apiClient.request<PaginatedResponse<Post>>(`/v1/posts/mine${buildQuery(params)}`, {
      auth: true,
    });
  },

  async create(input: CreatePostInput): Promise<Post> {
    const res = await apiClient.request<DataResponse<Post>>("/v1/posts", {
      method: "POST",
      body: input,
      auth: true,
    });
    return res.data;
  },

  async update(id: string, input: UpdatePostInput): Promise<Post> {
    const res = await apiClient.request<DataResponse<Post>>(`/v1/posts/${id}`, {
      method: "PUT",
      body: input,
      auth: true,
    });
    return res.data;
  },

  async remove(id: string): Promise<void> {
    await apiClient.request<void>(`/v1/posts/${id}`, {
      method: "DELETE",
      auth: true,
    });
  },
};
