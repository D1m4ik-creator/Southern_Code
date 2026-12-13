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
            const result = await api<Task>(
              `/tasks/${encodeURIComponent(taskId)}${path}`,
              init,
            );
            client.setQueryData(taskKey(taskId), result);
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
    save: (
      stage: string,
      fields: Record<string, string>,
      attachments: string[],
    ) => mutate(`${stagePath(stage)}/draft`, "PUT", { fields, attachments }),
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
    upload: (file: File, stage?: string) => {
      const body = new FormData();
      body.set("file", file);
      if (stage) body.set("stage_id", stage);
      return mutate("/files", "POST", body);
    },
  };
}
