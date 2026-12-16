import type { Page, Route } from "@playwright/test";
import type { Task, Schema, User } from "../../src/shared/api/types";
export const mentor: User = {
  login: "mentor",
  name: "Елена Козлова",
  role: "mentor",
};
export const trainee: User = {
  login: "trainee",
  name: "Алексей Смирнов",
  role: "trainee",
};
export const admin: User = {
  login: "admin",
  name: "Администратор",
  role: "admin",
};
const id = "0123456789abcdef0123456789abcdef";
export function makeTask(): Task {
  return {
    id,
    title: "Технология изготовления вала",
    description: "Подготовьте обоснованный результат по чертежу",
    mentor,
    trainee,
    department: "Технологический отдел",
    version: 1,
    created_at: "2026-12-13T08:00:00Z",
    updated_at: "2026-12-13T08:00:00Z",
    context: {
      id: "shaft-1",
      name: "Вал 1",
      sources: [
        {
          id: "drawing",
          reference: "Чертёж, лист 1",
          text: "Требование к материалу",
        },
      ],
    },
    documents: [],
    stages: [
      {
        id: "custom-stage",
        title: "Разбор чертежа",
        instructions: "Проверьте материал и требования к поверхностям.",
        fields: [
          {
            id: "custom_result",
            label: "Нестандартное поле из API",
            source: "drawing",
          },
        ],
        criteria: ["Результат содержит основание"],
        status: "working",
        submissions: [],
        comments: [],
      },
      {
        id: "next-stage",
        title: "Выбор заготовки",
        instructions: "Выберите заготовку",
        fields: [],
        status: "locked",
        submissions: [],
        comments: [],
      },
    ],
  };
}
export function checkedTask(): Task {
  const task = makeTask();
  task.stages[0].draft = {
    fields: { custom_result: "Сталь указана на чертеже" },
    attachments: [],
  };
  task.stages[0].check = {
    mode: "gigachat",
    summary: "Нужно уточнить основание",
    checked_at: "2026-12-13T09:00:00Z",
    findings: [
      {
        id: "actual-ai-id",
        origin: "gigachat",
        field: "custom_result",
        message: "Точность не подтверждена источником",
        source: "drawing",
      },
    ],
    sources: task.context.sources,
  };
  return task;
}
export function reviewTask(): Task {
  const task = checkedTask();
  const s = task.stages[0];
  s.submissions.push({
    id: "abcdefabcdefabcdefabcdefabcdefab",
    submitted_at: "2026-12-13T09:05:00Z",
    work: s.draft!,
    check: s.check!,
  });
  delete s.draft;
  delete s.check;
  s.status = "in_review";
  return task;
}
export type RequestLog = {
  path: string;
  method: string;
  body: Record<string, unknown> | null;
  csrf: string | undefined;
};
export async function mockApi(
  page: Page,
  options: {
    role?: "admin" | "mentor" | "trainee";
    task?: Task;
    authenticated?: boolean;
    conflictOnce?: boolean;
  } = {},
) {
  let task = options.task ?? makeTask();
  let user =
    options.role === "admin"
      ? admin
      : options.role === "mentor"
        ? mentor
        : trainee;
  let authenticated = options.authenticated ?? true;
  let conflict = options.conflictOnce ?? false;
  const requests: RequestLog[] = [];
  const respond = (route: Route, body: unknown, status = 200) =>
    route.fulfill({
      status,
      contentType: "application/json",
      body: JSON.stringify(body),
    });
  await page.route("**/api/v1/**", async (route) => {
    const req = route.request(),
      path = new URL(req.url()).pathname.replace("/api/v1", ""),
      method = req.method();
    let body: Record<string, unknown> | null = null;
    try {
      body = req.postDataJSON();
    } catch {
      /* multipart */
    }
    requests.push({
      path,
      method,
      body,
      csrf: req.headers()["x-csrf-protection"],
    });
    if (path === "/auth/login") {
      authenticated = true;
      user =
        body?.login === "admin"
          ? admin
          : body?.login === "mentor"
            ? mentor
            : trainee;
      return respond(route, {
        user,
        session_id: id,
        access_expires_at: "2027-01-01T00:00:00Z",
        refresh_expires_at: "2027-02-01T00:00:00Z",
      });
    }
    if (path === "/auth/logout") {
      authenticated = false;
      return route.fulfill({ status: 204 });
    }
    if (!authenticated)
      return respond(
        route,
        { error: { code: "unauthorized", message: "Войдите в систему" } },
        401,
      );
    if (path === "/me") return respond(route, user);
    if (path === "/notifications/summary")
      return respond(route, { unread: 0, last_id: 0 });
    if (path === "/notifications/stream")
      return route.fulfill({
        contentType: "text/event-stream",
        body: ": test\n\n",
      });
    if (path === "/notifications" || path === "/review-queue")
      return respond(route, []);
    if (path.endsWith("/timer") && method === "GET")
      return respond(route, {
        version: task.version,
        submission_id: task.stages[0].submissions.at(-1)?.id ?? "",
        timer: null,
        elapsed_seconds: 0,
        server_time: new Date().toISOString(),
      });
    if (path === "/dashboard") {
      const s =
        task.stages.find(
          (s) => s.status !== "accepted" && s.status !== "locked",
        ) ?? task.stages.at(-1)!;
      const progress: Schema<"Progress"> = {
        id,
        title: task.title,
        subject: task.context.name,
        department: task.department,
        trainee,
        status:
          s.status === "in_review"
            ? "in_review"
            : task.completed_at
              ? "completed"
              : "working",
        stage_id: s.id,
        stage_title: s.title,
        accepted: task.stages.filter((s) => s.status === "accepted").length,
        total: task.stages.length,
        pending_findings:
          s.status === "in_review"
            ? (s.submissions.at(-1)?.check.findings.length ?? 0)
            : 0,
        revisions: s.submissions.length,
        returns: 0,
        confirmed_findings: 0,
        review_minutes: 0,
        timed_reviews: 0,
        total_reviews: 0,
        version: task.version,
        created_at: task.created_at,
        updated_at: task.updated_at,
      };
      return respond(route, {
        trainees: [trainee],
        tasks: [progress],
        awaiting_review: progress.status === "in_review" ? 1 : 0,
        need_help: 0,
        reworking: 0,
        completed: 0,
      });
    }
    if (path === "/trainees" || path === "/contacts")
      return respond(route, [user.role === "mentor" ? trainee : mentor]);
    if (
      path.endsWith("/chat") ||
      path.endsWith("/versions") ||
      path.startsWith("/messages/") ||
      path === "/auth/sessions"
    )
      return respond(route, []);
    if (path === `/tasks/${id}`) return respond(route, task);
    if (path === `/tasks/${id}/document-history`)
      return respond(route, {
        items: task.documents,
        active_ids: task.documents
          .filter(
            (document) =>
              !task.documents.some((next) => next.supersedes === document.id),
          )
          .map((document) => document.id),
      });
    if (path === `/tasks/${id}/files` && method === "POST") {
      const multipart = req.postDataBuffer()?.toString("utf8") ?? "";
      const version = Number(
        /name="version"\r\n\r\n(\d+)/.exec(multipart)?.[1],
      );
      const stageId = /name="stage_id"\r\n\r\n([^\r]+)/.exec(multipart)?.[1];
      requests.at(-1)!.body = { version, stage_id: stageId };
      if (version !== task.version)
        return respond(
          route,
          {
            error: {
              code: "version_conflict",
              message: "Неверная версия загрузки",
            },
          },
          409,
        );
      task.documents.push({
        id: "f".repeat(32),
        name: "result.txt",
        content_type: "text/plain",
        size: 12,
        sha256: "a".repeat(64),
        stage_id: stageId,
        author: trainee.login,
        created_at: "2026-12-13T10:00:00Z",
      });
      task.version++;
      return respond(route, task);
    }
    if (path.includes("/stages/") && method !== "GET") {
      const s = task.stages[0];
      if (conflict && path.endsWith("/draft")) {
        conflict = false;
        task = { ...task, version: task.version + 1 };
        return respond(
          route,
          {
            error: { code: "version_conflict", message: "Карточка изменилась" },
          },
          409,
        );
      }
      if (body?.version !== task.version)
        return respond(
          route,
          { error: { code: "version_conflict", message: "Неверная версия" } },
          409,
        );
      if (path.endsWith("/draft")) {
        s.draft = {
          fields: body.fields as Record<string, string>,
          attachments: body.attachments as string[],
        };
        delete s.check;
      }
      if (path.endsWith("/check")) s.check = checkedTask().stages[0].check;
      if (path.endsWith("/submit")) {
        s.submissions.push({
          id: "abcdefabcdefabcdefabcdefabcdefab",
          work: s.draft!,
          check: s.check!,
          submitted_at: "2026-12-13T09:05:00Z",
        });
        delete s.draft;
        delete s.check;
        s.status = "in_review";
      }
      if (path.endsWith("/review")) {
        s.submissions.at(-1)!.review = {
          decision: body.decision as "accepted",
          comment: String(body.comment),
          findings: body.findings as Record<string, "confirm" | "dismiss">,
          author: mentor.login,
          reviewed_at: "2026-12-13T10:00:00Z",
        };
        s.status =
          body.decision === "accepted" ? "accepted" : "changes_requested";
        if (s.status === "accepted") task.stages[1].status = "working";
      }
      task.version++;
      task.updated_at = "2026-12-13T10:00:00Z";
      return respond(route, task);
    }
    return respond(
      route,
      { error: { code: "not_found", message: "Не найдено" } },
      404,
    );
  });
  return { requests, getTask: () => task, id };
}
