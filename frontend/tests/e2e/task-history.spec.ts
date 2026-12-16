import { test, expect } from "@playwright/test";
import { mockApi, makeTask } from "./api";
import type { Task } from "../../src/shared/api/types";
import { readFile } from "node:fs/promises";

async function setup(
  page: import("@playwright/test").Page,
  role: "mentor" | "trainee" = "mentor",
  conflict = false,
) {
  const old = makeTask();
  old.version = 1;
  old.stages[0].draft = {
    fields: { custom_result: "Old answer" },
    attachments: [],
  };
  const first = {
    id: "old-file",
    name: "old.txt",
    content_type: "text/plain",
    size: 9,
    sha256: "a".repeat(64),
    author: "mentor",
    created_at: "2026-12-15T10:00:00Z",
    revision: "A",
    root_id: "old-file",
  };
  const second = {
    ...first,
    id: "new-file",
    name: "new.txt",
    revision: "B",
    supersedes: first.id,
    created_at: "2026-12-15T11:00:00Z",
    sha256: "b".repeat(64),
  };
  old.documents = [first];
  const task = structuredClone(old);
  task.version = 4;
  task.documents.push(second);
  task.stages[0].draft = {
    fields: { custom_result: "Current answer" },
    attachments: [],
  };
  const mock = await mockApi(page, { role, task });
  const snapshots = new Map<number, Task>([
    [1, structuredClone(old)],
    [4, structuredClone(task)],
  ]);
  const writes: Record<string, unknown>[] = [];
  const meta = (version: number) => ({
    version,
    recorded_at: "2026-12-15T11:00:00Z",
    actor: "mentor",
    reason: version === 1 ? "Исходное состояние" : "Сохранён черновик",
    accepted: 0,
    total: 2,
    documents: snapshots.get(version)?.documents.length ?? 0,
  });
  await page.route("**/api/v1/tasks/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith("/document-history"))
      return route.fulfill({
        json: {
          items: [first, second],
          active_ids: task.documents.some((d) => d.id === second.id)
            ? [second.id]
            : [first.id],
        },
      });
    if (path.endsWith("/history"))
      return route.fulfill({
        json: [...snapshots.keys()].sort((a, b) => b - a).map(meta),
      });
    if (/\/history\/\d+$/.test(path)) {
      const v = Number(path.split("/").at(-1));
      return route.fulfill({ json: { ...meta(v), task: snapshots.get(v) } });
    }
    if (path.endsWith("/restore")) {
      const input = route.request().postDataJSON();
      writes.push(input);
      if (conflict) {
        conflict = false;
        task.version++;
        snapshots.set(task.version, structuredClone(task));
        return route.fulfill({
          status: 409,
          json: {
            error: { code: "version_conflict", message: "Карточка изменилась" },
          },
        });
      }
      const source = snapshots.get(Number(input.source_version))!;
      task.stages = structuredClone(source.stages);
      task.documents = structuredClone(source.documents);
      task.version++;
      task.restored_from = Number(input.source_version);
      task.restored_at = "2026-12-16T10:00:00Z";
      snapshots.set(task.version, structuredClone(task));
      return route.fulfill({ json: task });
    }
    if (path.endsWith("/files/old-file"))
      return route.fulfill({ contentType: "text/plain", body: "old bytes" });
    return route.fallback();
  });
  return { mock, task, writes };
}
async function chooseOld(page: import("@playwright/test").Page) {
  await page
    .getByRole("button", { name: "Версии задания", exact: true })
    .click();
  await page
    .getByRole("combobox", { name: "Версия задания", exact: true })
    .click();
  await page.getByRole("option", { name: /^Версия 1/ }).click();
  await expect(
    page
      .getByRole("dialog", { name: "История задания", exact: true })
      .getByText("Old answer", { exact: true }),
  ).toBeVisible();
}
test("mentor previews a whole snapshot and restores it with explicit confirmation", async ({
  page,
}) => {
  const { mock, task, writes } = await setup(page);
  await page.goto(`/tasks/${mock.id}`);
  await chooseOld(page);
  const button = page.getByRole("button", {
    name: "Восстановить эту версию",
    exact: true,
  });
  await expect(button).toBeDisabled();
  await page
    .getByLabel("Причина восстановления *", { exact: true })
    .fill("Вернуть исходное задание");
  await expect(button).toBeDisabled();
  await page.getByRole("checkbox").check();
  await button.click();
  await expect(
    page.getByRole("dialog", { name: "История задания", exact: true }),
  ).toHaveCount(0);
  expect(writes).toEqual([
    { version: 4, source_version: 1, reason: "Вернуть исходное задание" },
  ]);
  expect(task.version).toBe(5);
  expect(task.documents).toHaveLength(1);
});
test("a stale restore is not repeated and keeps the selected version and reason", async ({
  page,
}) => {
  const { mock, writes } = await setup(page, "mentor", true);
  await page.goto(`/tasks/${mock.id}`);
  await chooseOld(page);
  await page
    .getByLabel("Причина восстановления *", { exact: true })
    .fill("Моя причина");
  await page.getByRole("checkbox").check();
  await page
    .getByRole("button", { name: "Восстановить эту версию", exact: true })
    .click();
  await expect(
    page.getByText("Карточка изменилась", { exact: true }),
  ).toBeVisible();
  expect(writes).toHaveLength(1);
  await expect(
    page.getByLabel("Причина восстановления *", { exact: true }),
  ).toHaveValue("Моя причина");
  await expect(page.getByRole("checkbox")).not.toBeChecked();
  await page.getByRole("checkbox").check();
  await page
    .getByRole("button", { name: "Восстановить эту версию", exact: true })
    .click();
  await expect(
    page.getByRole("dialog", { name: "История задания", exact: true }),
  ).toHaveCount(0);
  expect(writes[1].version).toBe(5);
});
test("trainee can view snapshots but cannot restore a task", async ({
  page,
}) => {
  const { mock } = await setup(page, "trainee");
  await page.goto(`/tasks/${mock.id}`);
  await chooseOld(page);
  await expect(
    page.getByRole("button", { name: "Восстановить эту версию", exact: true }),
  ).toHaveCount(0);
  await expect(
    page.getByLabel("Причина восстановления *", { exact: true }),
  ).toHaveCount(0);
});
test("all document revisions remain downloadable after a whole-task rollback", async ({
  page,
}) => {
  const { mock, task } = await setup(page);
  task.documents = task.documents.slice(0, 1);
  await page.goto(`/tasks/${mock.id}`);
  await page.getByRole("tab", { name: "Документы · 1", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "old.txt", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "new.txt", exact: true }),
  ).toHaveCount(0);
  await page
    .getByRole("combobox", { name: "Редакции документов", exact: true })
    .click();
  await page.getByRole("option", { name: "Все редакции", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "new.txt", exact: true }),
  ).toBeVisible();
  const archived = page.locator(".document-entry").filter({
    has: page.getByRole("button", { name: "new.txt", exact: true }),
  });
  await expect(
    archived.getByText("B · Архивная", { exact: true }),
  ).toBeVisible();
  await expect(
    archived.getByRole("button", { name: "Новая редакция", exact: true }),
  ).toHaveCount(0);
  const saved = page.waitForEvent("download");
  await page
    .getByRole("button", { name: "Скачать old.txt", exact: true })
    .click();
  const download = await saved;
  expect(download.suggestedFilename()).toBe("old.txt");
  expect(await readFile((await download.path())!, "utf8")).toBe("old bytes");
});
for (const dirty of [false, true])
  test(`trainee form handles a remote rollback (dirty: ${dirty})`, async ({
    page,
  }) => {
    await page.addInitScript(() => {
      class Stream extends EventTarget {
        constructor() {
          super();
          (window as unknown as { streams: Stream[] }).streams.push(this);
        }
        close() {}
      }
      Object.defineProperty(window, "streams", { value: [] });
      Object.defineProperty(window, "EventSource", { value: Stream });
    });
    const { mock, task } = await setup(page, "trainee");
    await page.goto(`/tasks/${mock.id}`);
    const input = page.getByLabel("Нестандартное поле из API", { exact: true });
    await expect(input).toHaveValue("Current answer");
    await expect
      .poll(() =>
        page.evaluate(
          () =>
            (window as unknown as { streams: EventTarget[] }).streams.length,
        ),
      )
      .toBeGreaterThan(0);
    if (dirty) await input.fill("My unsaved draft");
    task.version++;
    task.restored_at = "2026-12-16T12:00:00Z";
    task.restored_from = 1;
    task.stages[0].draft = {
      fields: { custom_result: "Restored answer" },
      attachments: [],
    };
    await page.evaluate((id) => {
      (window as unknown as { streams: EventTarget[] }).streams
        .at(-1)!
        .dispatchEvent(
          new MessageEvent("notification", {
            data: JSON.stringify({ id: 42, kind: "restored", task_id: id }),
          }),
        );
    }, mock.id);
    await expect(input).toHaveValue(
      dirty ? "My unsaved draft" : "Restored answer",
    );
    if (dirty)
      await expect(
        page.getByText(
          "Наставник восстановил предыдущую версию задания. Ваш несохранённый текст остался в форме.",
          { exact: true },
        ),
      ).toBeVisible();
  });

test("unsaved text stays available when a remote rollback closes the open stage", async ({
  page,
}) => {
  await page.addInitScript(() => {
    class Stream extends EventTarget {
      constructor() {
        super();
        (window as unknown as { streams: Stream[] }).streams.push(this);
      }
      close() {}
    }
    Object.defineProperty(window, "streams", { value: [] });
    Object.defineProperty(window, "EventSource", { value: Stream });
  });
  const { mock, task } = await setup(page, "trainee");
  await page.goto(`/tasks/${mock.id}`);
  const input = page.getByLabel("Нестандартное поле из API", { exact: true });
  await expect(input).toHaveValue("Current answer");
  await expect
    .poll(() =>
      page.evaluate(
        () => (window as unknown as { streams: EventTarget[] }).streams.length,
      ),
    )
    .toBeGreaterThan(0);
  await input.fill("My unsaved draft before closing");
  task.version++;
  task.restored_at = "2026-12-16T13:00:00Z";
  task.restored_from = 1;
  task.stages[0].status = "locked";
  delete task.stages[0].draft;
  task.stages[1].status = "working";
  await page.evaluate(
    (id) =>
      (window as unknown as { streams: EventTarget[] }).streams
        .at(-1)!
        .dispatchEvent(
          new MessageEvent("notification", {
            data: JSON.stringify({ id: 42, kind: "restored", task_id: id }),
          }),
        ),
    mock.id,
  );
  await expect(
    page.getByRole("heading", {
      name: "Несохранённый текст до восстановления",
      exact: true,
    }),
  ).toBeVisible();
  await expect(input).toHaveValue("My unsaved draft before closing");
  await expect(input).toHaveAttribute("readonly", "");
});
