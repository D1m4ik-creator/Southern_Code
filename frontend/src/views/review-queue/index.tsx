"use client";
import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Clock3, RefreshCw, ArrowUpRight } from "lucide-react";
import { useSession } from "@/entities/user";
import { queueLabels } from "@/entities/review-workspace";
import { api } from "@/shared/api/client";
import type { Schema } from "@/shared/api/types";
import {
  Badge,
  Button,
  Card,
  EmptyState,
  ErrorState,
  Input,
  Spinner,
} from "@/shared/ui";
import { Select } from "@/shared/ui/select";
import { NavigationLink as Link } from "@/shared/ui/navigation-link";
import { formatDate } from "@/shared/lib/utils";

export function ReviewQueueView() {
  const { data: user } = useSession();
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 60000);
    return () => clearInterval(timer);
  }, []);
  function waiting(since: string) {
    const minutes = Math.max(0, Math.floor((now - Date.parse(since)) / 60000));
    if (!Number.isFinite(minutes)) return "Дата ожидания не определена";
    if (minutes < 1) return "Меньше минуты";
    if (minutes < 60) return `${minutes} мин`;
    if (minutes < 1440)
      return `${Math.floor(minutes / 60)} ч ${minutes % 60} мин`;
    return `${Math.floor(minutes / 1440)} д ${Math.floor((minutes % 1440) / 60)} ч`;
  }
  const [kind, setKind] = useState("");
  const [search, setSearch] = useState("");
  const [trainee, setTrainee] = useState("");
  const query = useQuery({
    queryKey: ["review-queue"],
    queryFn: () => api<Schema<"QueueItem">[]>("/review-queue"),
    enabled: user?.role === "mentor",
    refetchInterval: 15000,
  });
  if (user?.role !== "mentor")
    return (
      <EmptyState
        title="Очередь доступна наставнику"
        description="Ваши задания и решения наставника находятся в разделе «Мои задания»."
      />
    );
  const rows = query.data ?? [];
  const trainees = [
    ...new Map(rows.map((r) => [r.trainee.login, r.trainee])).values(),
  ];
  const filtered = rows.filter(
    (r) =>
      (!kind || r.kind === kind) &&
      (!trainee || r.trainee.login === trainee) &&
      `${r.title} ${r.stage_title} ${r.trainee.name}`
        .toLowerCase()
        .includes(search.toLowerCase()),
  );
  return (
    <div className="review-queue-page stack">
      <header className="page-header">
        <div>
          <span className="eyebrow">РАБОЧЕЕ МЕСТО НАСТАВНИКА</span>
          <h1>Очередь проверок</h1>
          <p>
            Сначала самые ранние события. Проверки, доработка и вопросы команды.
          </p>
        </div>
        <Button
          variant="secondary"
          busy={query.isFetching}
          onClick={() => void query.refetch()}
        >
          <RefreshCw size={16} />
          Обновить
        </Button>
      </header>
      <div className="queue-summary">
        {Object.entries(queueLabels).map(([key, title]) => (
          <button
            key={key}
            className={`card queue-stat ${kind === key ? "is-active" : ""}`}
            aria-pressed={kind === key}
            onClick={() => setKind(kind === key ? "" : key)}
          >
            <span>{title}</span>
            <strong>{rows.filter((r) => r.kind === key).length}</strong>
          </button>
        ))}
      </div>
      <Card className="workspace-card stack">
        <div className="review-filters">
          <Input
            aria-label="Поиск в очереди"
            placeholder="Задание, этап или стажёр"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
          <Select
            label="Вид события"
            value={kind}
            onValueChange={setKind}
            options={[
              { value: "", label: "Все события" },
              ...Object.entries(queueLabels).map(([value, label]) => ({
                value,
                label,
              })),
            ]}
          />
          <Select
            label="Стажёр"
            value={trainee}
            onValueChange={setTrainee}
            options={[
              { value: "", label: "Все стажёры" },
              ...trainees.map((u) => ({ value: u.login, label: u.name })),
            ]}
          />
        </div>
        {query.isPending ? (
          <Spinner label="Загружаем очередь…" />
        ) : query.isError ? (
          <ErrorState error={query.error} retry={() => void query.refetch()} />
        ) : !filtered.length ? (
          <EmptyState
            title="В очереди пока нет событий"
            description={
              rows.length
                ? "Измените фильтры, чтобы увидеть другие события."
                : "Здесь появятся сданные работы и вопросы стажёров."
            }
          />
        ) : (
          <div className="queue-list">
            {filtered.map((row) => (
              <article
                className="queue-entry"
                key={`${row.task_id}:${row.stage_id}:${row.kind}`}
              >
                <div className="row-between">
                  <Badge
                    tone={
                      row.kind === "help" || row.kind === "changes_requested"
                        ? "amber"
                        : "green"
                    }
                  >
                    {queueLabels[row.kind]}
                  </Badge>
                  <span className="muted small">
                    <Clock3 size={14} /> Ожидание {waiting(row.since)} · с{" "}
                    {formatDate(row.since, true)}
                  </span>
                </div>
                <h2>{row.title}</h2>
                <p>
                  {row.stage_title} · {row.trainee.name}
                </p>
                {row.attempt > 0 && (
                  <p className="muted small">
                    Попытка {row.attempt}
                    {row.kind === "resubmitted" &&
                      ` · изменено полей: ${row.changed_fields.length} · файлов +${row.added_files} / −${row.removed_files}`}
                  </p>
                )}
                {row.previous_comment && (
                  <blockquote>
                    <small>Предыдущий комментарий</small>
                    <p>{row.previous_comment}</p>
                  </blockquote>
                )}
                {row.help && (
                  <blockquote>
                    <small>Вопрос стажёра</small>
                    <p>{row.help}</p>
                  </blockquote>
                )}
                <Link
                  className="button button--secondary"
                  href={`/tasks/${encodeURIComponent(row.task_id)}?stage=${encodeURIComponent(row.stage_id)}${row.submission_id ? `&submission=${encodeURIComponent(row.submission_id)}` : ""}`}
                >
                  Открыть этап <ArrowUpRight size={16} />
                </Link>
              </article>
            ))}
          </div>
        )}
      </Card>
    </div>
  );
}
