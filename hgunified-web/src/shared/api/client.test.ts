import { describe, expect, it, vi } from "vitest";
import { ApiError, createApiClient, type TokenStorage } from "./client";
import type { TokenPair } from "@/shared/types/api";

function makeMemoryStorage(initial?: Partial<TokenPair>): TokenStorage {
  let access = initial?.access_token ?? null;
  let refresh = initial?.refresh_token ?? null;
  return {
    getAccessToken: () => access,
    getRefreshToken: () => refresh,
    setTokens: (t) => {
      access = t.access_token;
      refresh = t.refresh_token;
    },
    clear: () => {
      access = null;
      refresh = null;
    },
  };
}

describe("createApiClient", () => {
  it("attaches Bearer token and retries once after a single-flight refresh on 401", async () => {
    const storage = makeMemoryStorage({
      access_token: "expired-access",
      refresh_token: "valid-refresh",
    });

    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.endsWith("/v1/auth/refresh")) {
        return new Response(
          JSON.stringify({
            data: {
              user: { id: "u1", email: "demo@example.com", name: "Demo" },
              tokens: {
                access_token: "fresh-access",
                refresh_token: "fresh-refresh",
                token_type: "Bearer",
                expires_in: 900,
              },
            },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        );
      }

      const authHeader = (init?.headers as Record<string, string>)?.Authorization;
      if (authHeader === "Bearer expired-access") {
        return new Response(
          JSON.stringify({ error: { code: "unauthorized", message: "Expired" } }),
          { status: 401, headers: { "Content-Type": "application/json" } }
        );
      }

      return new Response(JSON.stringify({ data: { id: "u1" } }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    });

    const client = createApiClient({
      baseUrl: "http://localhost:8081",
      fetchImpl: fetchMock as unknown as typeof fetch,
      storage,
    });

    const result = await client.request<{ data: { id: string } }>("/v1/users/me", { auth: true });
    expect(result.data.id).toBe("u1");
    expect(storage.getAccessToken()).toBe("fresh-access");
    expect(storage.getRefreshToken()).toBe("fresh-refresh");
    expect(fetchMock).toHaveBeenCalledTimes(3);
  });

  it("normalizes backend error responses into ApiError", async () => {
    const storage = makeMemoryStorage();
    const fetchMock = vi.fn(async () => {
      return new Response(
        JSON.stringify({
          error: {
            code: "validation_error",
            message: "Please check the highlighted fields.",
            details: { title: "Title is too short." },
            request_id: "req-123",
          },
        }),
        { status: 422, headers: { "Content-Type": "application/json" } }
      );
    });

    const client = createApiClient({
      baseUrl: "http://localhost:8081",
      fetchImpl: fetchMock as unknown as typeof fetch,
      storage,
    });

    await expect(client.request("/v1/posts", { method: "POST", body: {} })).rejects.toMatchObject({
      name: "ApiError",
      status: 422,
      code: "validation_error",
      details: { title: "Title is too short." },
      requestId: "req-123",
    });
    expect(new ApiError(400, { code: "bad_request", message: "Bad" })).toBeInstanceOf(Error);
  });
});
