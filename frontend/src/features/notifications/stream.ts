"use client";
import { useEffect } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { taskKey } from "@/entities/task";
import { api } from "@/shared/api/client";

export function useNotificationStream(lastID?: number) {
  const client = useQueryClient();
  useEffect(() => {
    if (lastID === undefined || typeof EventSource === "undefined") return;
    let active = true,
      cursor = lastID,
      delay = 2000;
    let stream: EventSource | undefined;
    let timer: ReturnType<typeof setTimeout> | undefined;
    function reconnect() {
      stream?.close();
      if (!active || timer) return;
      timer = setTimeout(async () => {
        timer = undefined;
        try {
          // The shared API client coordinates refresh-cookie rotation across tabs.
          await api("/me");
          if (active) connect();
        } catch {
          if (active) reconnect();
        }
      }, delay);
      delay = Math.min(delay * 2, 30000);
    }
    function connect() {
      stream = new EventSource(`/api/v1/notifications/stream?after=${cursor}`, {
        withCredentials: true,
      });
      stream.addEventListener("notification", (event) => {
        try {
          const item = JSON.parse((event as MessageEvent).data);
          if (!Number.isSafeInteger(item.id) || item.id <= cursor) return;
          cursor = item.id;
          delay = 2000;
          if (item.kind === "restored" && typeof item.task_id === "string")
            void client.invalidateQueries({ queryKey: taskKey(item.task_id) });
          void client.invalidateQueries({ queryKey: ["notifications"] });
          void client.invalidateQueries({ queryKey: ["review-queue"] });
        } catch {
          reconnect();
        }
      });
      stream.addEventListener("auth_required", reconnect);
      stream.addEventListener("stream_error", reconnect);
      stream.onerror = reconnect;
    }
    connect();
    return () => {
      active = false;
      stream?.close();
      if (timer) clearTimeout(timer);
    };
  }, [client, lastID]);
}
