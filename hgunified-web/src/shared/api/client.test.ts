import { describe, expect, it, vi } from "vitest";
import { ApiError, createApiClient, type TokenStorage } from "./client";

function makeMemoryStorage(initialAccess: string | null = null): TokenStorage {
  let access = initialAccess;
  return {
    getAccessToken: () => access,
    setAccessToken: (token) => {
      access = token;
    },
    setTokens: (t) => {
      access = t.access_token;
    },
    clear: () => {
      access = null;
    },
  };
}

describe("createApiClient", () => {
  it("attaches Bearer token and retries once after a single-flight cookie refresh with CSRF on 401", async () => {
    const storage = makeMemoryStorage("expired-access");

    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      expect(init?.credentials).toBe("include");

      if (url.endsWith("/v1/auth/refresh")) {
        const headers = init?.headers as Record<string, string>;
        expect(headers["X-CSRF-Token"]).toBe("csrf-abc");
        expect(init?.body).toBeUndefined();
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
      getCsrfToken: () => "csrf-abc",
    });

    const [r1, r2] = await Promise.all([
      client.request<{ data: { id: string } }>("/v1/users/me", { auth: true }),
      client.request<{ data: { id: string } }>("/v1/users/me", { auth: true }),
    ]);

    expect(r1.data.id).toBe("u1");
    expect(r2.data.id).toBe("u1");
    expect(storage.getAccessToken()).toBe("fresh-access");
    const refreshCalls = fetchMock.mock.calls.filter(([u]) =>
      String(u).endsWith("/v1/auth/refresh")
    );
    expect(refreshCalls).toHaveLength(1);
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
