import { test, expect } from "@playwright/test";
import { mockApi, mentor } from "./api";

test("SSE refreshes notifications immediately and renews an expired session", async ({
  page,
}) => {
  await page.addInitScript(() => {
    class Stream extends EventTarget {
      closed = false;
      onerror: (() => void) | null = null;
      constructor(public url: string) {
        super();
        (window as unknown as { streams: Stream[] }).streams.push(this);
      }
      close() {
        this.closed = true;
      }
    }
    Object.defineProperty(window, "streams", { value: [] });
    Object.defineProperty(window, "EventSource", { value: Stream });
  });
  await mockApi(page, { role: "mentor" });
  let unread = 0,
    last = 42,
    expired = false,
    refreshes = 0;
  await page.route("**/api/v1/notifications/summary", (route) =>
    route.fulfill({ json: { unread, last_id: last } }),
  );
  await page.route("**/api/v1/me", (route) =>
    route.fulfill(
      expired
        ? {
            status: 401,
            json: { error: { code: "unauthorized", message: "Expired" } },
          }
        : { json: mentor },
    ),
  );
  await page.route("**/api/v1/auth/refresh", (route) => {
    expired = false;
    refreshes++;
    return route.fulfill({ json: {} });
  });
  await page.goto("/tasks");
  await expect
    .poll(() =>
      page.evaluate(
        () =>
          (window as unknown as { streams: { url: string }[] }).streams.at(-1)
            ?.url,
      ),
    )
    .toContain("after=42");
  unread = 1;
  last = 43;
  await page.evaluate(() => {
    const stream = (window as unknown as { streams: EventTarget[] }).streams.at(
      -1,
    )!;
    stream.dispatchEvent(
      new MessageEvent("notification", { data: JSON.stringify({ id: 43 }) }),
    );
  });
  await expect(
    page.getByRole("button", {
      name: "Уведомления, непрочитанных: 1",
      exact: true,
    }),
  ).toBeVisible({ timeout: 5000 });
  await expect
    .poll(() =>
      page.evaluate(
        () =>
          (window as unknown as { streams: { url: string }[] }).streams.at(-1)
            ?.url,
      ),
    )
    .toContain("after=43");
  expired = true;
  await page.evaluate(() => {
    (window as unknown as { streams: EventTarget[] }).streams
      .at(-1)!
      .dispatchEvent(new MessageEvent("auth_required"));
  });
  await expect.poll(() => refreshes, { timeout: 10000 }).toBe(1);
  await expect
    .poll(() =>
      page.evaluate(
        () =>
          (
            window as unknown as { streams: { closed: boolean }[] }
          ).streams.filter((s) => !s.closed).length,
      ),
    )
    .toBe(1);
  await expect(
    page.getByRole("link", { name: "Задания команды", exact: true }),
  ).toBeVisible();
});
