"use client";
import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Bell } from "lucide-react";
import { toast } from "sonner";
import { api, errorMessage, json } from "@/shared/api/client";
import type { Schema } from "@/shared/api/types";
import { Button, EmptyState, ErrorState, Modal, Spinner } from "@/shared/ui";
import { NavigationLink as Link } from "@/shared/ui/navigation-link";
import { formatDate } from "@/shared/lib/utils";

import { taskKey } from "@/entities/task";
import { useNotificationStream } from "./stream";

type Notification = Schema<"TaskNotification">;
const labels = {
  assigned: "Назначено задание",
  overdue: "Срок задания истёк",
  restored: "Задание восстановлено",
  submitted: "Работа сдана",
  resubmitted: "Повторная сдача",
  help: "Запрос помощи",
  comment: "Новый комментарий",
  accepted: "Этап принят",
  changes_requested: "Нужна доработка",
};
const key = ["notifications"];
export function Notifications() {
  const client = useQueryClient();
  const [open, setOpen] = useState(false),
    [loadingMore, setLoadingMore] = useState(false),
    [more, setMore] = useState(true);
  const query = useQuery({
    queryKey: key,
    structuralSharing: (old, incoming) =>
      [
        ...new Map(
          [
            ...((old as Notification[]) ?? []),
            ...(incoming as Notification[]),
          ].map((item) => [item.id, item]),
        ).values(),
      ].sort((a, b) => b.id - a.id),
    refetchInterval: 15000,
    queryFn: async () => {
      const previous = client.getQueryData<Notification[]>(key) ?? [];
      const oldest = previous.at(-1)?.id;
      const incoming: Notification[] = [];
      let before: number | undefined;
      while (true) {
        const batch = await api<Notification[]>(
          `/notifications?limit=30${before ? `&before=${before}` : ""}`,
        );
        incoming.push(...batch);
        if (
          !previous.length ||
          batch.length < 30 ||
          (oldest !== undefined && (batch.at(-1)?.id ?? Infinity) <= oldest)
        )
          break;
        const cursor = batch.at(-1)?.id;
        if (!cursor || cursor === before) break;
        before = cursor;
      }
      for (const item of incoming)
        if (
          item.kind === "restored" &&
          !previous.some((old) => old.id === item.id)
        ) {
          void client.invalidateQueries({ queryKey: taskKey(item.task_id) });
        }
      return incoming;
    },
  });
  const summary = useQuery({
    queryKey: ["notifications", "summary"],
    queryFn: ({ signal }) =>
      api<Schema<"NotificationSummary">>("/notifications/summary", { signal }),
    refetchInterval: 15000,
  });
  useNotificationStream(summary.data?.last_id);
  const items = query.data ?? [],
    unread = summary.data?.unread ?? 0;
  async function loadMore() {
    const last = items.at(-1)?.id;
    if (!last) return;
    setLoadingMore(true);
    try {
      const batch = await api<Notification[]>(
        `/notifications?limit=30&before=${last}`,
      );
      client.setQueryData<Notification[]>(key, (current) =>
        [
          ...new Map(
            [...(current ?? []), ...batch].map((n) => [n.id, n]),
          ).values(),
        ].sort((a, b) => b.id - a.id),
      );
      setMore(batch.length === 30);
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      setLoadingMore(false);
    }
  }
  async function read(item: Notification) {
    setOpen(false);
    if (item.read_at) return;
    try {
      await api(`/notifications/${item.id}/read`, json("PUT"));
      client.setQueryData<Notification[]>(key, (current) =>
        current?.map((n) =>
          n.id === item.id ? { ...n, read_at: new Date().toISOString() } : n,
        ),
      );
      await client.invalidateQueries({
        queryKey: ["notifications", "summary"],
      });
    } catch (e) {
      toast.error(errorMessage(e));
    }
  }
  return (
    <>
      <Button
        variant="ghost"
        className="notifications-trigger"
        title="Уведомления"
        aria-label={`Уведомления${unread ? `, непрочитанных: ${unread}` : ""}`}
        onClick={() => setOpen(true)}
      >
        <Bell size={18} />
        {unread > 0 && (
          <span className="notification-count">
            {unread > 99 ? "99+" : unread}
          </span>
        )}
      </Button>
      <Modal
        open={open}
        onOpenChange={setOpen}
        title="Уведомления"
        description="Назначения, сдачи и решения по вашим заданиям."
      >
        {summary.isError && (
          <ErrorState
            error={summary.error}
            retry={() => void summary.refetch()}
          />
        )}
        {query.isPending ? (
          <Spinner />
        ) : query.isError ? (
          <ErrorState error={query.error} retry={() => void query.refetch()} />
        ) : !items.length ? (
          <EmptyState
            title="Пока нет уведомлений"
            description="Новые события появятся здесь автоматически."
          />
        ) : (
          <div className="notification-list">
            {items.map((item) => (
              <Link
                className={`notification-item ${!item.read_at ? "is-unread" : ""}`}
                key={item.id}
                href={`/tasks/${encodeURIComponent(item.task_id)}?stage=${encodeURIComponent(item.stage_id)}`}
                onClick={() => void read(item)}
              >
                <strong>{labels[item.kind]}</strong>
                <span>{item.title}</span>
                <small>
                  {formatDate(item.created_at, true)}
                  {!item.read_at ? " · Не прочитано" : ""}
                </small>
              </Link>
            ))}
            {more && items.length >= 30 && (
              <Button
                variant="secondary"
                busy={loadingMore}
                onClick={() => void loadMore()}
              >
                Загрузить ещё
              </Button>
            )}
          </div>
        )}
      </Modal>
    </>
  );
}
