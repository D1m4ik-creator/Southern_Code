import { expect, test, type Page } from "@playwright/test";
import { mockApi, reviewTask } from "./api";
import type { Schema } from "../../src/shared/api/types";
import { readFile } from "node:fs/promises";

async function workspace(
  page: Page,
  role: "mentor" | "trainee" = "mentor",
  conflictOnce = false,
) {
  const task = reviewTask();
  const current = task.stages[0].submissions[0];
  const original = structuredClone(current);
  original.id = "previous-submission";
  original.work.fields.custom_result = "60%";
  original.review = {
    author: "mentor",
    decision: "changes_requested",
    comment: "Сверьте контакт с п. 5",
    findings: { "actual-ai-id": "confirm" },
    reviewed_at: "2026-12-13T09:10:00Z",
  };
  current.work.fields.custom_result = "80%";
  task.stages[0].submissions.unshift(original);
  task.documents.push({
    id: "drawing-file",
    name: "Чертёж.pdf",
    content_type: "application/pdf",
    size: 47080,
    sha256: "a".repeat(64),
    author: "mentor",
    created_at: "2026-12-13T08:00:00Z",
  });
  const mock = await mockApi(page, { role, task });
  let timer: Schema<"ReviewTimer"> | null = null;
  let reviews: Schema<"ProofAssessment">[] = [];
  const missed: Schema<"ProofMissed">[] = [];
  let attestation: Schema<"ProofEvidence"> | undefined;
  let conflict = conflictOnce;
  let read = false;
  const writes: {
    resource: string;
    body: Record<string, unknown>;
    csrf?: string;
  }[] = [];
  await page.route("**/api/v1/**", async (route) => {
    const request = route.request(),
      url = new URL(request.url()),
      path = url.pathname,
      method = request.method();
    const send = (data: unknown, status = 200) =>
      route.fulfill({ status, json: data });
    if (path.endsWith("/review-queue"))
      return send([
        {
          task_id: task.id,
          title: task.title,
          version: task.version,
          trainee: task.trainee,
          stage_id: "custom-stage",
          stage_title: "Разбор чертежа",
          kind: "resubmitted",
          since: "2026-12-15T10:00:00Z",
          submission_id: current.id,
          attempt: 2,
          changed_fields: ["custom_result"],
          added_files: 1,
          removed_files: 0,
          previous_comment: "Сверьте контакт с п. 5",
        },
        {
          task_id: task.id,
          title: task.title,
          version: task.version,
          trainee: task.trainee,
          stage_id: "custom-stage",
          stage_title: "Разбор чертежа",
          kind: "help",
          since: "2026-12-15T10:00:00Z",
          attempt: 2,
          changed_fields: [],
          added_files: 0,
          removed_files: 0,
          help: "Как подтвердить значение?",
        },
      ]);
    if (path.endsWith("/notifications/summary"))
      return send({ unread: read ? 0 : 1, last_id: 42 });
    if (path.endsWith("/notifications"))
      return send([
        {
          id: 42,
          kind: "comment",
          task_id: task.id,
          stage_id: "custom-stage",
          title: "Проверьте контакт",
          created_at: "2026-12-15T10:00:00Z",
          ...(read ? { read_at: "2026-12-15T11:00:00Z" } : {}),
        },
      ]);
    if (path.endsWith("/notifications/42/read")) {
      read = true;
      writes.push({
        resource: "read",
        body: {},
        csrf: request.headers()["x-csrf-protection"],
      });
      return route.fulfill({ status: 204 });
    }
    if (path.endsWith("/files/drawing-file"))
      return route.fulfill({
        contentType: "application/pdf",
        body: await readFile("docs/defense/reports/shaft-1.pdf"),
      });
    if (path.endsWith("/comparison"))
      return send({
        from: original.id,
        to: current.id,
        fields: [
          {
            field: "custom_result",
            before: "60%",
            after: "80%",
            change: "modified",
          },
        ],
        added_attachments: [],
        removed_attachments: [],
        previous_review: original.review,
        comments: [],
      });
    const resource = path.split("/").at(-1)!;
    if (
      !path.includes("/submissions/") ||
      !["timer", "evidence", "finding-reviews", "missed-findings"].includes(
        resource,
      )
    )
      return route.fallback();
    if (method === "GET") {
      if (resource === "timer")
        return send({
          version: task.version,
          submission_id: current.id,
          timer,
          elapsed_seconds: timer?.seconds ?? 0,
          server_time: new Date().toISOString(),
        });
      if (resource === "evidence")
        return send({
          submission_id: current.id,
          items: [
            {
              finding: current.check.findings[0],
              submitted_value: "80%",
              source: task.context.sources[0],
              locator_status: attestation
                ? "mentor_attested"
                : "curated_reference",
              ...(attestation
                ? {
                    attestation,
                    document: task.documents[0],
                    source_url: `/api/v1/tasks/${task.id}/files/drawing-file`,
                  }
                : {}),
            },
          ],
        });
      if (resource === "finding-reviews")
        return send({
          submission_id: current.id,
          items: reviews,
          missed_findings: missed,
        });
    }
    const body = request.postDataJSON();
    writes.push({
      resource,
      body,
      csrf: request.headers()["x-csrf-protection"],
    });
    if (conflict && resource === "finding-reviews") {
      conflict = false;
      task.version++;
      return send(
        {
          error: {
            code: "version_conflict",
            message: "Карточка изменилась. Повторите после сверки.",
          },
        },
        409,
      );
    }
    if (body.version !== task.version)
      return send(
        { error: { code: "version_conflict", message: "Неверная версия" } },
        409,
      );
    const at = new Date().toISOString();
    if (resource === "timer") {
      const before = timer?.seconds ?? 0;
      timer = {
        status:
          body.action === "start" || body.action === "resume"
            ? "running"
            : body.action === "pause"
              ? "paused"
              : body.action === "finish"
                ? "completed"
                : timer!.status,
        seconds: body.action === "adjust" ? body.seconds : before,
        events: [
          ...(timer?.events ?? []),
          {
            action: body.action,
            author: "mentor",
            at,
            before_seconds: before,
            after_seconds: body.action === "adjust" ? body.seconds : before,
            ...(body.reason ? { reason: body.reason } : {}),
          },
        ],
      };
    }
    if (resource === "finding-reviews")
      reviews = body.items.map((item: Schema<"ProofAssessmentInput">) => ({
        ...item,
        author: "mentor",
        reviewed_at: at,
      }));
    if (resource === "evidence")
      attestation = { ...body.items[0], author: "mentor", attested_at: at };
    if (resource === "missed-findings")
      missed.push({
        ...body,
        id: "missed-1",
        author: "mentor",
        created_at: at,
      });
    task.version++;
    return send(task);
  });
  return { ...mock, writes };
}

test("очередь сохраняет отдельные события одного этапа и ведёт к сдаче", async ({
  page,
}) => {
  const mock = await workspace(page);
  await page.goto("/review-queue");
  await expect(page.locator(".queue-entry")).toHaveCount(2);
  await page
    .getByRole("combobox", { name: "Вид события", exact: true })
    .click();
  await page
    .getByRole("option", { name: "Повторная сдача", exact: true })
    .click();
  await expect(page.locator(".queue-entry")).toHaveCount(1);
  await page.getByRole("link", { name: "Открыть этап" }).click();
  await expect(page).toHaveURL(
    new RegExp(`/tasks/${mock.id}\\?stage=custom-stage&submission=`),
  );
  await expect(
    page.getByRole("heading", { name: "Доказательства и качество проверки" }),
  ).toBeVisible();
});

test("сравнение показывает значения и прошлое решение, а не только счётчики", async ({
  page,
}) => {
  const mock = await workspace(page);
  await page.goto(`/tasks/${mock.id}`);
  await page.getByRole("tab", { name: "История · 2", exact: true }).click();
  await expect(page.locator(".diff-before")).toContainText("60%");
  await expect(page.locator(".diff-after")).toContainText("80%");
  await expect(page.locator(".comparison-feedback")).toContainText(
    "Сверьте контакт с п. 5",
  );
});

test("таймер запускается вручную, корректируется с причиной и исключает ручные минуты из решения", async ({
  page,
}) => {
  const mock = await workspace(page);
  await page.goto(`/tasks/${mock.id}`);
  expect(mock.writes.filter((w) => w.resource === "timer")).toHaveLength(0);
  await page
    .getByRole("button", { name: "Начать проверку", exact: true })
    .click();
  await page.getByRole("button", { name: "Пауза", exact: true }).click();
  await page
    .getByRole("button", { name: "Скорректировать", exact: true })
    .click();
  await page
    .getByRole("spinbutton", { name: "Активное время, секунд" })
    .fill("420");
  await page
    .getByLabel("Причина корректировки", { exact: true })
    .fill("Исключено постороннее обсуждение");
  await page.getByRole("button", { name: "Сохранить корректировку" }).click();
  await expect(
    page.getByLabel("Активное время проверки", { exact: true }),
  ).toHaveText("00:07:00");
  await page.getByRole("button", { name: "Продолжить", exact: true }).click();
  await page.getByRole("radio", { name: "Отклонить", exact: true }).check();
  await page
    .getByRole("button", { name: "Принять этап…", exact: true })
    .click();
  await page
    .getByRole("button", { name: "Подтвердить принятие", exact: true })
    .click();
  await expect
    .poll(() => mock.requests.filter((r) => r.path.endsWith("/review")).length)
    .toBe(1);
  expect(
    mock.requests.find((r) => r.path.endsWith("/review"))!.body,
  ).not.toHaveProperty("minutes");
  expect(
    mock.writes
      .filter((w) => w.resource === "timer")
      .map((w) => w.body.version),
  ).toEqual([1, 2, 3, 4]);
  expect(mock.writes.every((w) => w.csrf === "1")).toBe(true);
});

test("оценка, пропущенная ошибка и подтверждение источника публикуются отдельно; PDF показывает локатор", async ({
  page,
}) => {
  const mock = await workspace(page);
  await page.goto(
    `/tasks/${mock.id}?stage=custom-stage&submission=abcdefabcdefabcdefabcdefabcdefab`,
  );
  await page.getByText("Оценить замечание", { exact: true }).click();
  await page
    .getByRole("combobox", { name: "Оценка замечания", exact: true })
    .click();
  await page.getByRole("option", { name: "Рекомендация", exact: true }).click();
  await page
    .getByLabel("Основание оценки", { exact: true })
    .fill("Это совет по оформлению, а не нарушение чертежа");
  await page
    .getByRole("button", { name: "Опубликовать оценку", exact: true })
    .click();
  await expect(page.locator(".published-assessment")).toContainText(
    "Рекомендация",
  );
  expect(mock.getTask().stages[0].status).toBe("in_review");
  await page
    .getByRole("button", { name: "Зафиксировать пропущенную ошибку" })
    .click();
  await page
    .getByLabel("Что пропущено", { exact: true })
    .fill("Не указана поверхность контроля");
  await page.getByLabel("Основание", { exact: true }).fill("Пункт 5");
  await page.getByRole("button", { name: "Опубликовать ошибку" }).click();
  await expect(
    page.getByText("Не указана поверхность контроля", { exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Подтвердить по оригиналу" }).click();
  const dialog = page.getByRole("dialog", {
    name: "Подтверждение по первоисточнику",
  });
  await dialog.getByRole("combobox", { name: "Документ задания" }).click();
  await page.getByRole("option", { name: "Чертёж.pdf" }).click();
  await dialog.getByLabel("Лист / пункт", { exact: true }).fill("Лист 1, п. 5");
  await dialog
    .getByLabel("Цитата из оригинала", { exact: true })
    .fill("Пятно контакта 80%");
  await dialog
    .getByLabel("Область на странице · необязательно", { exact: true })
    .fill("0.2, 0.4, 0.6, 0.1");
  await dialog.getByRole("button", { name: "Опубликовать привязку" }).click();
  await expect(
    page.getByText("Подтверждено наставником", { exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Чертёж.pdf", exact: true }).click();
  const preview = page.getByRole("dialog", { name: "Чертёж.pdf", exact: true });
  await expect(preview.locator("canvas")).toBeVisible({ timeout: 30000 });
  await expect(
    preview.getByLabel("Выделенный фрагмент документа"),
  ).toBeInViewport();
  await expect(
    preview.getByText("Страница 1 из 4", { exact: true }),
  ).toBeVisible();
  await page.screenshot({ path: "test-results/review-evidence-pdf.png" });
  expect(mock.writes.map((w) => w.body.version)).toEqual([1, 2, 3]);
  expect(mock.requests.filter((r) => r.path.endsWith("/review"))).toHaveLength(
    0,
  );
});

test("при конфликте версия обновляется, ввод сохраняется, запись сама не повторяется", async ({
  page,
}) => {
  const mock = await workspace(page, "mentor", true);
  await page.goto(
    `/tasks/${mock.id}?stage=custom-stage&submission=abcdefabcdefabcdefabcdefabcdefab`,
  );
  await page.getByText("Оценить замечание", { exact: true }).click();
  await page
    .getByLabel("Основание оценки", { exact: true })
    .fill("Проверено по оригиналу");
  await page
    .getByRole("button", { name: "Опубликовать оценку", exact: true })
    .click();
  await expect(
    page.getByText("Карточка изменилась. Повторите после сверки.", {
      exact: true,
    }),
  ).toBeVisible();
  await expect(
    page.getByLabel("Основание оценки", { exact: true }),
  ).toHaveValue("Проверено по оригиналу");
  expect(mock.writes).toHaveLength(1);
  await page
    .getByRole("button", { name: "Опубликовать оценку", exact: true })
    .click();
  await expect(page.locator(".published-assessment")).toContainText(
    "Проверено по оригиналу",
  );
  expect(mock.writes.map((w) => w.body.version)).toEqual([1, 2]);
});

test("стажёр видит доказательства и оценки, но не таймер и действия наставника", async ({
  page,
}) => {
  const mock = await workspace(page, "trainee");
  await page.goto(
    `/tasks/${mock.id}?stage=custom-stage&submission=abcdefabcdefabcdefabcdefabcdefab`,
  );
  await expect(
    page.getByText("Подготовленная карточка", { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByText("Оценить замечание", { exact: true }),
  ).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "Подтвердить по оригиналу" }),
  ).toHaveCount(0);
  expect(mock.requests.some((r) => r.path.endsWith("/timer"))).toBe(false);
});

test("уведомление помечается прочитанным и открывает нужный этап", async ({
  page,
}) => {
  const mock = await workspace(page);
  await page.goto("/tasks");
  await page.getByRole("button", { name: /Уведомления/ }).click();
  const dialog = page.getByRole("dialog", { name: "Уведомления", exact: true });
  await expect(
    dialog.getByText("Не прочитано", { exact: false }),
  ).toBeVisible();
  await dialog.getByRole("link", { name: /Проверьте контакт/ }).click();
  await expect(page).toHaveURL(
    new RegExp(`/tasks/${mock.id}\\?stage=custom-stage`),
  );
  await expect
    .poll(() => mock.writes.filter((w) => w.resource === "read").length)
    .toBe(1);
});

test("новые страницы не обрезаются на телефоне", async ({ page }) => {
  const mock = await workspace(page);
  await page.setViewportSize({ width: 390, height: 844 });
  for (const path of [
    "/review-queue",
    `/tasks/${mock.id}?stage=custom-stage&submission=abcdefabcdefabcdefabcdefabcdefab`,
  ]) {
    await page.goto(path);
    await expect(
      page.getByRole("heading", {
        name:
          path === "/review-queue"
            ? "Очередь проверок"
            : "Доказательства и качество проверки",
        exact: true,
      }),
    ).toBeVisible();
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth),
    ).toBeLessThanOrEqual(390);
    await page.screenshot({
      path:
        path === "/review-queue"
          ? "test-results/review-queue-mobile.png"
          : "test-results/review-evidence-mobile.png",
    });
  }
});
