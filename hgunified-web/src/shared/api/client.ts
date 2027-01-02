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
  setAccessToken(token: string | null): void;
  setTokens(tokens: TokenPair): void;
  clear(): void;
}

export interface RequestOptions {
  method?: "GET" | "POST" | "PUT" | "PATCH" | "DELETE";
  body?: unknown;
  auth?: boolean;
  csrf?: boolean;
  headers?: Record<string, string>;
  mockStatus?: number;
  mockDelayMs?: number;
}

export interface ApiClientOptions {
  baseUrl?: string;
  fetchImpl?: typeof fetch;
  storage: TokenStorage;
  getCsrfToken?: () => string | null;
  getActiveTeamId?: () => string | null;
  onAuthExpired?: () => void;
}

// Reads a cookie value by name from document.cookie when running in a browser.
export function readCookie(name: string): string | null {
  if (typeof document === "undefined" || !document.cookie) {
    return null;
  }
  const prefix = `${name}=`;
  for (const part of document.cookie.split(";")) {
    const trimmed = part.trim();
    if (trimmed.startsWith(prefix)) {
      return decodeURIComponent(trimmed.slice(prefix.length));
    }
  }
  return null;
}

// Creates a typed HTTP client with in-memory access token and cookie + CSRF single-flight refresh.
export function createApiClient(opts: ApiClientOptions) {
  const baseUrl = (opts.baseUrl ?? appConfig.apiBaseUrl).replace(/\/+$/, "");
  const fetchFn = opts.fetchImpl ?? globalThis.fetch.bind(globalThis);
  const getCsrf = opts.getCsrfToken ?? (() => readCookie("hg_csrf_token"));
  let refreshInFlight: Promise<AuthPayload | null> | null = null;

  async function refreshSession(): Promise<AuthPayload | null> {
    if (refreshInFlight) {
      return refreshInFlight;
    }

    refreshInFlight = (async () => {
      try {
        const headers: Record<string, string> = {
          Accept: "application/json",
        };
        const csrfToken = getCsrf();
        if (csrfToken) {
          headers["X-CSRF-Token"] = csrfToken;
        }
        const res = await fetchFn(`${baseUrl}/v1/auth/refresh`, {
          method: "POST",
          headers,
          credentials: "include",
        });
        if (!res.ok) {
          opts.storage.clear();
          opts.onAuthExpired?.();
          return null;
        }
        const json = (await res.json()) as DataResponse<AuthPayload>;
        opts.storage.setTokens(json.data.tokens);
        return json.data;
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
      if (!headers["X-Team-ID"] && opts.getActiveTeamId) {
        const activeTeamId = opts.getActiveTeamId();
        if (activeTeamId) {
          headers["X-Team-ID"] = activeTeamId;
        }
      }
    }

    if (options.csrf) {
      const csrfToken = getCsrf();
      if (csrfToken) {
        headers["X-CSRF-Token"] = csrfToken;
      }
    }

    // Optional dev helpers for testing loading and error states against cmd/mock.
    if (options.mockStatus !== undefined) {
      headers["X-Mock-Status"] = String(options.mockStatus);
    }
    if (options.mockDelayMs !== undefined) {
      headers["X-Mock-Delay-Ms"] = String(options.mockDelayMs);
    }

    const response = await fetchFn(`${baseUrl}${path}`, {
      method: options.method ?? "GET",
      headers,
      credentials: "include",
      body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
    });

    if (response.status === 401 && options.auth && !retried) {
      const refreshed = await refreshSession();
      if (refreshed?.tokens.access_token) {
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

  return { request, refreshSession };
}

// Access token stays in memory only so XSS cannot read it from localStorage.
// The refresh token lives in an httpOnly cookie managed by the backend.
let inMemoryAccessToken: string | null = null;

export const memoryTokenStorage: TokenStorage = {
  getAccessToken: () => inMemoryAccessToken,
  setAccessToken: (token: string | null) => {
    inMemoryAccessToken = token;
  },
  setTokens: (tokens: TokenPair) => {
    inMemoryAccessToken = tokens.access_token;
  },
  clear: () => {
    inMemoryAccessToken = null;
  },
};

const ACTIVE_TEAM_KEY = "hg_active_team_id";
let inMemoryActiveTeamId: string | null = null;

export const activeTeamStorage = {
  get(): string | null {
    if (inMemoryActiveTeamId) return inMemoryActiveTeamId;
    if (typeof window !== "undefined" && window.localStorage) {
      inMemoryActiveTeamId = window.localStorage.getItem(ACTIVE_TEAM_KEY);
    }
    return inMemoryActiveTeamId;
  },
  set(teamId: string | null) {
    inMemoryActiveTeamId = teamId;
    if (typeof window !== "undefined" && window.localStorage) {
      if (teamId) {
        window.localStorage.setItem(ACTIVE_TEAM_KEY, teamId);
      } else {
        window.localStorage.removeItem(ACTIVE_TEAM_KEY);
      }
    }
  },
};

export const apiClient = createApiClient({
  storage: memoryTokenStorage,
  getActiveTeamId: () => activeTeamStorage.get(),
});
