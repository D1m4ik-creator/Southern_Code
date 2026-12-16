import { test, expect } from "@playwright/test";
import { mockApi, mentor, trainee } from "./api";
const message = (id: number) => ({
  id,
  from: "mentor",
  to: "trainee",
  text: `history-${id}`,
  created_at: "2026-12-15T10:00:00Z",
});

for (const postFirst of [true, false])
  test(`messages keep every page and concurrent response (POST first: ${postFirst})`, async ({
    page,
  }) => {
    await mockApi(page);
    let release!: () => void;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    let hold = false;
    const cursors: number[] = [];
    await page.route("**/api/v1/messages/mentor**", async (route) => {
      if (route.request().method() === "POST") {
        if (!postFirst) await gate;
        else release();
        return route.fulfill({
          status: 201,
          json: {
            ...message(252),
            from: "trainee",
            to: "mentor",
            text: "sent-252",
          },
        });
      }
      const params = new URL(route.request().url()).searchParams;
      const after = Number(params.get("after") ?? 0);
      // Match the real API: an omitted cursor is valid, an explicit zero is not.
      if (params.has("after") && (!Number.isInteger(after) || after < 1))
        return route.fulfill({
          status: 422,
          json: {
            error: { code: "validation", message: "проверьте параметр after" },
          },
        });
      cursors.push(after);
      if (after === 250 && hold) {
        if (postFirst) await gate;
        else release();
      }
      return route.fulfill({
        json: Array.from({ length: hold ? 251 : 250 }, (_, i) => message(i + 1))
          .filter((m) => m.id > after)
          .slice(0, 100),
      });
    });
    await page.goto("/messages");
    await expect(page.getByText("history-250", { exact: true })).toBeVisible();
    hold = true;
    await page.getByLabel("Текст сообщения", { exact: true }).fill("sent-252");
    await page
      .getByRole("button", { name: "Отправить сообщение", exact: true })
      .click();
    await expect(page.getByText("sent-252", { exact: true })).toBeVisible();
    await expect(page.getByText("history-251", { exact: true })).toBeVisible({
      timeout: 10000,
    });
    for (const id of [1, 100, 101, 200, 201, 250, 251])
      await expect(
        page.getByText(`history-${id}`, { exact: true }),
      ).toHaveCount(1);
    expect(cursors).toContain(100);
    expect(cursors).toContain(200);
    expect(cursors).toContain(250);
  });

for (const fail of [false, true])
  test(`sending retains the next draft (network failure: ${fail})`, async ({
    page,
  }) => {
    await mockApi(page);
    let release!: () => void;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    await page.route("**/api/v1/messages/mentor**", async (route) => {
      if (route.request().method() === "POST") {
        await gate;
        return route.fulfill(
          fail
            ? {
                status: 503,
                json: {
                  error: { code: "unavailable", message: "Попробуйте позже" },
                },
              }
            : {
                status: 201,
                json: {
                  ...message(1),
                  from: "trainee",
                  to: "mentor",
                  text: "first",
                },
              },
        );
      }
      return route.fulfill({ json: [] });
    });
    await page.goto("/messages");
    const input = page.getByLabel("Текст сообщения", { exact: true });
    await input.fill("first");
    await page
      .getByRole("button", { name: "Отправить сообщение", exact: true })
      .click();
    await input.fill("next draft");
    release();
    if (fail)
      await expect(
        page.getByText("Попробуйте позже", { exact: true }),
      ).toBeVisible();
    else await expect(page.getByText("first", { exact: true })).toBeVisible();
    await expect(input).toHaveValue("next draft");
  });

test("notification total includes unread events outside the loaded page and refreshes on focus", async ({
  page,
}) => {
  await mockApi(page, { role: "mentor" });
  let unread = 5;
  await page.route("**/api/v1/notifications/summary", (route) =>
    route.fulfill({ json: { unread, last_id: 35 } }),
  );
  await page.route("**/api/v1/notifications?**", (route) =>
    route.fulfill({
      json: Array.from({ length: 30 }, (_, i) => ({
        id: 35 - i,
        kind: "comment",
        title: "Read item",
        task_id: "test",
        stage_id: "test",
        read_at: "2026-12-15T10:00:00Z",
        created_at: "2026-12-15T10:00:00Z",
      })),
    }),
  );
  await page.goto("/tasks");
  await expect(
    page.getByRole("button", {
      name: "Уведомления, непрочитанных: 5",
      exact: true,
    }),
  ).toBeVisible();
  unread = 0;
  await page.evaluate(() => {
    window.dispatchEvent(new Event("visibilitychange"));
    window.dispatchEvent(new Event("focus"));
  });
  await expect(
    page.getByRole("button", { name: "Уведомления", exact: true }),
  ).toBeVisible({ timeout: 20000 });
});

test("learning plan recovers from another editor without erasing the draft", async ({
  page,
}) => {
  await mockApi(page, { role: "mentor" });
  let version = 1;
  const sent: number[] = [];
  await page.route("**/api/v1/trainees/trainee/learning", (route) =>
    route.fulfill({
      json: {
        trainee,
        path: { plan: { version, goal: "Initial", task_ids: [] }, tasks: [] },
        competencies: [],
        recommendations: [],
        calculation: "Test",
      },
    }),
  );
  await page.route("**/api/v1/trainees/trainee/plan", (route) => {
    const input = route.request().postDataJSON();
    sent.push(input.version);
    return route.fulfill(
      input.version === version
        ? { json: {} }
        : {
            status: 409,
            json: {
              error: { code: "version_conflict", message: "План изменён" },
            },
          },
    );
  });
  await page.goto("/learning");
  await page
    .getByRole("button", { name: "Изменить план", exact: true })
    .click();
  await page.getByLabel("Цель *", { exact: true }).fill("My goal");
  version = 2;
  await page
    .getByRole("button", { name: "Сохранить план", exact: true })
    .click();
  await expect(page.getByText("План изменён", { exact: true })).toBeVisible();
  await expect(page.getByLabel("Цель *", { exact: true })).toHaveValue(
    "My goal",
  );
  await page
    .getByRole("button", { name: "Сохранить план", exact: true })
    .click();
  await expect(
    page.getByRole("dialog", { name: "План обучения", exact: true }),
  ).toHaveCount(0);
  expect(sent).toEqual([1, 2]);
});

test("another tab switches the active user and signs out both workspaces", async ({
  page,
  context,
}) => {
  const other = await context.newPage();
  let user: typeof mentor | null = trainee;
  for (const tab of [page, other]) {
    await mockApi(tab);
    await tab.route("**/api/v1/me", (route) =>
      route.fulfill(
        user
          ? { json: user }
          : {
              status: 401,
              json: { error: { code: "unauthorized", message: "Войдите" } },
            },
      ),
    );
    await tab.route("**/api/v1/auth/refresh", (route) =>
      route.fulfill({
        status: 401,
        json: { error: { code: "unauthorized", message: "Войдите" } },
      }),
    );
    await tab.goto("/tasks");
  }
  await expect(
    page.getByRole("link", { name: "Мои задания", exact: true }),
  ).toBeVisible();
  user = mentor;
  const broadcast = () => {
    const channel = new BroadcastChannel("southern-code:session");
    channel.postMessage("changed");
    channel.close();
  };
  await other.evaluate(broadcast);
  await expect(
    page.getByRole("link", { name: "Стажёры и обучение", exact: true }),
  ).toBeVisible();
  user = null;
  await other.evaluate(broadcast);
  await expect(page).toHaveURL(/\/login/);
  await expect(
    page.getByRole("button", { name: "Войти", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: "Стажёры и обучение", exact: true }),
  ).toHaveCount(0);
});

test("reading an older loaded notification in another tab updates its indicator", async ({
  page,
}) => {
  await mockApi(page, { role: "mentor" });
  let read = false;
  await page.route("**/api/v1/notifications/summary", (route) =>
    route.fulfill({ json: { unread: read ? 0 : 1, last_id: 35 } }),
  );
  await page.route("**/api/v1/notifications?**", (route) => {
    const before = Number(
      new URL(route.request().url()).searchParams.get("before") ?? 1000,
    );
    return route.fulfill({
      json: Array.from({ length: 35 }, (_, i) => ({
        id: 35 - i,
        kind: "comment",
        title: `notification-title-${35 - i}`,
        task_id: "test",
        stage_id: "test",
        created_at: "2026-12-15T10:00:00Z",
        ...(35 - i !== 1 || read ? { read_at: "2026-12-15T10:00:00Z" } : {}),
      }))
        .filter((item) => item.id < before)
        .slice(0, 30),
    });
  });
  await page.goto("/tasks");
  await page
    .getByRole("button", { name: "Уведомления, непрочитанных: 1", exact: true })
    .click();
  await page
    .getByRole("button", { name: "Загрузить ещё", exact: true })
    .click();
  const old = page
    .locator(".notification-item")
    .filter({ has: page.getByText("notification-title-1", { exact: true }) });
  await expect(old).toHaveClass(/is-unread/);
  read = true;
  await expect(old).not.toHaveClass(/is-unread/, { timeout: 20000 });
  await page.getByRole("button", { name: "Закрыть", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "Уведомления", exact: true }),
  ).toBeVisible();
});

test("empty conversation omits the cursor on initial and repeated requests", async ({
  page,
}) => {
  await mockApi(page);
  const cursors: (string | null)[] = [];
  await page.route("**/api/v1/messages/mentor**", (route) => {
    const after = new URL(route.request().url()).searchParams.get("after");
    cursors.push(after);
    if (after !== null && Number(after) < 1)
      return route.fulfill({
        status: 422,
        json: {
          error: { code: "validation", message: "проверьте параметр after" },
        },
      });
    return route.fulfill({ json: [] });
  });
  await page.goto("/messages");
  await expect(
    page.getByText("Начните разговор", { exact: true }),
  ).toBeVisible();
  await expect
    .poll(() => cursors.length, { timeout: 10000 })
    .toBeGreaterThanOrEqual(2);
  expect(cursors.every((cursor) => cursor === null)).toBe(true);
  await expect(
    page.getByText("Не удалось загрузить данные", { exact: true }),
  ).toHaveCount(0);
});
