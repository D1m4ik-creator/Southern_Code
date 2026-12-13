import { afterEach, describe, expect, it, vi } from "vitest";
import { request, api, ApiError } from "@/shared/api/client";
import { responseError } from "@/shared/api/errors";
const ok = (body: unknown) => Response.json(body);
afterEach(() => {
  vi.unstubAllGlobals();
});
describe("Cookie API client", () => {
  it("sends cookies and CSRF headers without manufacturing a bearer token", async () => {
    const fetcher = vi.fn().mockResolvedValue(ok({}));
    vi.stubGlobal("fetch", fetcher);
    await request("/api/v1/tasks", { method: "POST", body: "{}" });
    const options = fetcher.mock.calls[0][1] as RequestInit;
    expect(options.credentials).toBe("include");
    expect(new Headers(options.headers).get("X-CSRF-Protection")).toBe("1");
    expect(new Headers(options.headers).has("Authorization")).toBe(false);
  });
  it("refreshes only once for concurrent unauthorized requests", async () => {
    let valid = false;
    let rotations = 0;
    vi.stubGlobal("navigator", {
      locks: {
        request: async (_name: string, callback: () => Promise<void>) =>
          callback(),
      },
    });
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string) => {
        if (path.endsWith("/auth/refresh")) {
          rotations++;
          await new Promise((r) => setTimeout(r, 10));
          valid = true;
          return ok({});
        }
        return valid ? ok({ name: "user" }) : new Response("", { status: 401 });
      }),
    );
    const results = await Promise.all([
      api("/tasks"),
      api("/dashboard"),
      api("/me"),
    ]);
    expect(results).toHaveLength(3);
    expect(rotations).toBe(1);
  });
  it("does not refresh login failures or version conflicts", async () => {
    const fetcher = vi
      .fn()
      .mockResolvedValue(new Response("", { status: 401 }));
    vi.stubGlobal("fetch", fetcher);
    await expect(
      request("/api/v1/auth/login", { method: "POST" }),
    ).rejects.toBeInstanceOf(ApiError);
    expect(fetcher).toHaveBeenCalledTimes(1);
    fetcher.mockResolvedValue(
      Response.json(
        { error: { code: "version_conflict", message: "Обновите карточку" } },
        { status: 409 },
      ),
    );
    await expect(api("/tasks/t", { method: "PUT" })).rejects.toMatchObject({
      status: 409,
      code: "version_conflict",
    });
    expect(fetcher).toHaveBeenCalledTimes(2);
  });
  it("handles empty successful responses and plain-text Go errors", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(new Response(null, { status: 204 })),
    );
    await expect(
      api("/auth/logout", { method: "POST" }),
    ).resolves.toBeUndefined();
    await expect(
      responseError(new Response("404 page not found", { status: 404 })),
    ).resolves.toMatchObject({
      status: 404,
      code: "http_error",
      message: "404 page not found",
    });
  });
  it("refuses off-origin API destinations", async () => {
    await expect(request("https://example.com/api/v1/tasks")).rejects.toThrow(
      "Недопустимый адрес",
    );
  });
});
