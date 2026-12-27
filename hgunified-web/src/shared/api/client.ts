import { appConfig } from "@/shared/config/env";
import type { ApiErrorBody, AuthPayload, DataResponse, TokenPair } from "@/shared/types/api";

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly details: Record<string, string>;
  readonly requestId?: string;

  constructor(status: number, body: ApiErrorBody) {
    super(body.message || "Request failed.");
    this.name = "ApiError";
    this.status = status;
    this.code = body.code || "request_failed";
    this.details = body.details ?? {};
    this.requestId = body.request_id;
  }
}

export interface TokenStorage {
  getAccessToken(): string | null;
  getRefreshToken(): string | null;
  setTokens(tokens: TokenPair): void;
  clear(): void;
}

export interface RequestOptions {
  method?: "GET" | "POST" | "PUT" | "PATCH" | "DELETE";
  body?: unknown;
  auth?: boolean;
  headers?: Record<string, string>;
  mockStatus?: number;
  mockDelayMs?: number;
}

export interface ApiClientOptions {
  baseUrl?: string;
  fetchImpl?: typeof fetch;
  storage: TokenStorage;
  onAuthExpired?: () => void;
}

// Creates a typed HTTP client with automatic Bearer token attach and single-flight refresh on 401.
export function createApiClient(opts: ApiClientOptions) {
  const baseUrl = (opts.baseUrl ?? appConfig.apiBaseUrl).replace(/\/+$/, "");
  const fetchFn = opts.fetchImpl ?? globalThis.fetch.bind(globalThis);
  let refreshInFlight: Promise<string | null> | null = null;

  async function refreshAccessToken(): Promise<string | null> {
    if (refreshInFlight) {
      return refreshInFlight;
    }

    const refreshToken = opts.storage.getRefreshToken();
    if (!refreshToken) {
      opts.storage.clear();
      opts.onAuthExpired?.();
      return null;
    }

    refreshInFlight = (async () => {
      try {
        const res = await fetchFn(`${baseUrl}/v1/auth/refresh`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ refresh_token: refreshToken }),
        });
        if (!res.ok) {
          opts.storage.clear();
          opts.onAuthExpired?.();
          return null;
        }
        const json = (await res.json()) as DataResponse<AuthPayload>;
        opts.storage.setTokens(json.data.tokens);
        return json.data.tokens.access_token;
      } catch {
        opts.storage.clear();
        opts.onAuthExpired?.();
        return null;
      } finally {
        refreshInFlight = null;
      }
    })();

    return refreshInFlight;
  }

  async function request<T>(
    path: string,
    options: RequestOptions = {},
    retried = false
  ): Promise<T> {
    const headers: Record<string, string> = {
      Accept: "application/json",
      ...(options.headers ?? {}),
    };

    if (options.body !== undefined) {
      headers["Content-Type"] = "application/json";
    }

    if (options.auth) {
      const token = opts.storage.getAccessToken();
      if (token) {
        headers.Authorization = `Bearer ${token}`;
      }
    }

    // Optional dev helpers for testing loading/error states against cmd/mock.
    if (options.mockStatus !== undefined) {
      headers["X-Mock-Status"] = String(options.mockStatus);
    }
    if (options.mockDelayMs !== undefined) {
      headers["X-Mock-Delay-Ms"] = String(options.mockDelayMs);
    }

    const response = await fetchFn(`${baseUrl}${path}`, {
      method: options.method ?? "GET",
      headers,
      body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
    });

    if (response.status === 401 && options.auth && !retried) {
      const newToken = await refreshAccessToken();
      if (newToken) {
        return request<T>(path, options, true);
      }
    }

    if (response.status === 204) {
      return undefined as T;
    }

    let parsed: unknown = null;
    const text = await response.text();
    if (text) {
      try {
        parsed = JSON.parse(text);
      } catch {
        parsed = null;
      }
    }

    if (!response.ok) {
      const errObj =
        parsed && typeof parsed === "object" && "error" in parsed
          ? (parsed as { error: ApiErrorBody }).error
          : { code: "http_error", message: `Request failed with status ${response.status}.` };
      throw new ApiError(response.status, errObj);
    }

    return parsed as T;
  }

  return { request };
}

const ACCESS_KEY = "hg_access_token";
const REFRESH_KEY = "hg_refresh_token";

export const browserTokenStorage: TokenStorage = {
  getAccessToken: () => localStorage.getItem(ACCESS_KEY),
  getRefreshToken: () => localStorage.getItem(REFRESH_KEY),
  setTokens: (tokens: TokenPair) => {
    localStorage.setItem(ACCESS_KEY, tokens.access_token);
    localStorage.setItem(REFRESH_KEY, tokens.refresh_token);
  },
  clear: () => {
    localStorage.removeItem(ACCESS_KEY);
    localStorage.removeItem(REFRESH_KEY);
  },
};

export const apiClient = createApiClient({
  storage: browserTokenStorage,
});
