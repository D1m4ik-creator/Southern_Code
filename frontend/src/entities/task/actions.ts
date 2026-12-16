"use client";
import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useState } from "react";
import { api, ApiError, json } from "@/shared/api/client";
import { SerialQueue } from "@/shared/lib/serial-queue";
import type { Task, Schema } from "@/shared/api/types";
import { taskKey } from "./keys";
const queue = new SerialQueue();
const conflicts = new Set<string>();
export function useTaskActions(taskId: string) {
  const client = useQueryClient();
  const [pending, setPending] = useState(0);
  const mutate = useCallback(
    async (
      path: string,
      method: string,
      body: Record<string, unknown> | FormData,
    ) => {
      setPending((v) => v + 1);
      try {
        return await queue.run(taskId, async () => {
          if (conflicts.has(taskId))
            throw new ApiError(
              409,
              "version_conflict",
              "Карточка изменилась. Сначала подтвердите работу с новой версией.",
            );
          const current = client.getQueryData<Task>(taskKey(taskId));
          if (!current) throw new Error("Карточка ещё загружается.");
          let init: RequestInit;
          if (body instanceof FormData) {
            body.set("version", String(current.version));
            init = { method, body };
          } else init = json(method, { ...body, version: current.version });
          try {
            // Resolve timer inside the same task queue as the decision. A timer may
            // have been started by another component since the form was opened.
            if (path.endsWith("/review") && !(body instanceof FormData)) {
              const stageId = decodeURIComponent(path.split("/")[2]);
              const submission = current.stages
                .find((s) => s.id === stageId)
                ?.submissions.at(-1);
              if (submission) {
                const timer = await api<Schema<"ReviewTimerResponse">>(
                  `/tasks/${encodeURIComponent(taskId)}/stages/${encodeURIComponent(stageId)}/submissions/${encodeURIComponent(submission.id)}/timer`,
                );
                if (timer.timer && init.body) {
                  const input = JSON.parse(String(init.body));
                  delete input.minutes;
                  init = json(method, input);
                }
              }
            }
            const result = await api<Task>(
              `/tasks/${encodeURIComponent(taskId)}${path}`,
              init,
            );
            const newest = client.getQueryData<Task>(taskKey(taskId));
            if (newest && newest.version > result.version)
              throw new ApiError(
                409,
                "version_conflict",
                "Задание изменено во время сохранения. Ваш текст остался в форме.",
              );
            client.setQueryData(taskKey(taskId), result);
            void client.invalidateQueries({
              queryKey: ["task-history", taskId],
            });
            void client.invalidateQueries({
              queryKey: ["document-history", taskId],
            });
            void client.invalidateQueries({
              queryKey: ["review-workspace", taskId],
            });
            void client.invalidateQueries({ queryKey: ["review-queue"] });
            void client.invalidateQueries({ queryKey: ["notifications"] });
            void client.invalidateQueries({ queryKey: ["dashboard"] });
            void client.invalidateQueries({ queryKey: ["learning"] });
            void client.invalidateQueries({ queryKey: ["analytics"] });
            return result;
          } catch (error) {
            if (
              error instanceof ApiError &&
              error.code === "version_conflict"
            ) {
              if (path.endsWith("/draft")) conflicts.add(taskId);
              await client.fetchQuery({
                queryKey: taskKey(taskId),
                queryFn: () =>
                  api<Task>(`/tasks/${encodeURIComponent(taskId)}`),
                staleTime: 0,
              });
            }
            throw error;
          }
        });
      } finally {
        setPending((v) => v - 1);
      }
    },
    [client, taskId],
  );
  const stagePath = (stage: string) => `/stages/${encodeURIComponent(stage)}`;
  return {
    pending: pending > 0,
    acknowledgeConflict: () => conflicts.delete(taskId),
    workspace: (
      stage: string,
      submission: string,
      resource: string,
      body: Record<string, unknown>,
      method = "PUT",
    ) =>
      mutate(
        `${stagePath(stage)}/submissions/${encodeURIComponent(submission)}/${resource}`,
        method,
        body,
      ),
    save: (
      stage: string,
      fields: Record<string, string>,
      attachments: string[],
    ) => mutate(`${stagePath(stage)}/draft`, "PUT", { fields, attachments }),
    restore: (source_version: number, reason: string) =>
      mutate("/restore", "POST", { source_version, reason }),
    deadline: (due_at: string | null) =>
      mutate("/deadline", "PATCH", { due_at }),
    hint: (stage: string, field: string) =>
      mutate(`${stagePath(stage)}/hints`, "POST", { field }),
    check: (stage: string) => mutate(`${stagePath(stage)}/check`, "POST", {}),
    submit: (stage: string) => mutate(`${stagePath(stage)}/submit`, "POST", {}),
    review: (stage: string, input: Omit<Schema<"ReviewInput">, "version">) =>
      mutate(`${stagePath(stage)}/review`, "POST", input),
    comment: (stage: string, text: string) =>
      mutate(`${stagePath(stage)}/comments`, "POST", { text }),
    help: (stage: string, text: string) =>
      mutate(`${stagePath(stage)}/help`, "PUT", { text }),
    variant: (variant: string, basis: string) =>
      mutate("/variant", "PUT", { variant, basis }),
    upload: (
      file: File,
      stage?: string,
      revision?: string,
      supersedes?: string,
    ) => {
      const body = new FormData();
      body.set("file", file);
      if (stage) body.set("stage_id", stage);
      if (revision) body.set("revision", revision);
      if (supersedes) body.set("supersedes", supersedes);
      return mutate("/files", "POST", body);
    },
  };
}
