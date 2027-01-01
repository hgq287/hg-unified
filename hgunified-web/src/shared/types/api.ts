import type { components } from "@/shared/api/generated";

type Schemas = components["schemas"];

export type User = Schemas["User"];
export type UserRole = User["role"];
export type TokenPair = Schemas["TokenPair"];
export type Post = Schemas["Post"];
export type Pagination = Schemas["Pagination"];
export type HealthResponse = Schemas["HealthResponse"];
export type AuditLog = Schemas["AuditLog"];
export type Session = Schemas["Session"];
export type CreatePostRequest = Schemas["CreatePostRequest"];
export type UpdatePostRequest = Schemas["UpdatePostRequest"];
export type UpdateUserRequest = Schemas["UpdateUserRequest"];

export interface AuthPayload {
  user: User;
  tokens: TokenPair;
}

export interface PaginatedResponse<T> {
  data: T[];
  pagination: Pagination;
}

export interface DataResponse<T> {
  data: T;
}

export interface ApiErrorBody {
  code: string;
  message: string;
  details?: Record<string, string>;
  request_id?: string;
}
