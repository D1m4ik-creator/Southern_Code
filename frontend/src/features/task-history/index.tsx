"use client";
import { useState } from "react";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { History, RotateCcw } from "lucide-react";
import { toast } from "sonner";
import { statusLabels, statusTone, useTaskActions } from "@/entities/task";
import { api, errorMessage } from "@/shared/api/client";
import type { Schema, Task } from "@/shared/api/types";
import { formatDate } from "@/shared/lib/utils";
import { runNavigationGuards } from "@/shared/lib/navigation-guards";
import {
  Badge,
  Button,
  EmptyState,
  ErrorState,
  Field,
  Input,
  Modal,
  Spinner,
  Textarea,
} from "@/shared/ui";
import { Select } from "@/shared/ui/select";
import { DocumentButton } from "@/shared/ui/document-button";

function Snapshot({ task }: { task: Task }) {
  return (
    <div className="stack task-snapshot">
      <h3>{task.title}</h3>
      {task.description && <p className="preserve-lines">{task.description}</p>}
      {task.due_at && (
        <small className="muted">Срок: {formatDate(task.due_at, true)}</small>
      )}
      {task.stages.map((stage, index) => {
        const work = stage.draft ?? stage.submissions.at(-1)?.work;
        return (
          <details className="finding" key={stage.id} open={index === 0}>
            <summary>
              <strong>
                {index + 1}. {stage.title}
              </strong>{" "}
              <Badge tone={statusTone(stage.status)}>
                {statusLabels[stage.status]}
              </Badge>
            </summary>
            <p className="preserve-lines muted">{stage.instructions}</p>
            {stage.fields.map((field) => (
              <div className="result-field" key={field.id}>
                <h4>{field.label}</h4>
                <p>{work?.fields[field.id] || "Не заполнено"}</p>
              </div>
            ))}
            <small className="muted">
              Сдач: {stage.submissions.length} · комментариев:{" "}
              {stage.comments.length}
            </small>
            {stage.submissions.map((submission, i) => (
              <details key={submission.id} className="source-citation">
                <summary>
                  Сдача {i + 1} · {formatDate(submission.submitted_at, true)}
                  {submission.review
                    ? ` · ${statusLabels[submission.review.decision]}`
                    : " · На проверке"}
                </summary>
                {Object.entries(submission.work.fields).map(
                  ([field, value]) => (
                    <p key={field}>
                      <strong>
                        {stage.fields.find((f) => f.id === field)?.label ??
                          field}
                        :
                      </strong>{" "}
                      {value || "Не заполнено"}
                    </p>
                  ),
                )}
                {submission.review && (
                  <blockquote>
                    {submission.review.author} ·{" "}
                    {submission.review.comment || "Без комментария"}
                  </blockquote>
                )}
              </details>
            ))}
            {!!stage.comments.length && (
              <details className="source-citation">
                <summary>Комментарии в этой версии</summary>
                {stage.comments.map((comment, i) => (
                  <p key={i}>
                    <strong>{comment.author}</strong> · {comment.text}
                  </p>
                ))}
              </details>
            )}
          </details>
        );
      })}
      <h3>Документы в этой версии · {task.documents?.length ?? 0}</h3>
      {task.documents?.map((document) => (
        <div className="finding" key={document.id}>
          <DocumentButton
            path={`/api/v1/tasks/${task.id}/files/${document.id}`}
            name={document.name}
          />
          <small className="muted">
            {document.revision || "Исходная редакция"} · {document.author}
          </small>
        </div>
      ))}
    </div>
  );
}
export function TaskHistory({ task, mentor }: { task: Task; mentor: boolean }) {
  const [open, setOpen] = useState(false),
    [selected, setSelected] = useState<number>(),
    [reason, setReason] = useState(""),
    [confirmed, setConfirmed] = useState(false),
    [error, setError] = useState("");
  const actions = useTaskActions(task.id);
  const history = useInfiniteQuery({
    queryKey: ["task-history", task.id, task.version],
    initialPageParam: undefined as number | undefined,
    queryFn: ({ pageParam, signal }) =>
      api<Schema<"TaskVersion">[]>(
        `/tasks/${task.id}/history?limit=30${pageParam ? `&before=${pageParam}` : ""}`,
        { signal },
      ),
    getNextPageParam: (page) =>
      page.length === 30 ? page.at(-1)?.version : undefined,
    enabled: open,
  });
  const snapshot = useQuery({
    queryKey: ["task-history", task.id, "snapshot", selected],
    queryFn: ({ signal }) =>
      api<Schema<"TaskVersionSnapshot">>(
        `/tasks/${task.id}/history/${selected}`,
        { signal },
      ),
    enabled: open && selected !== undefined,
  });
  const versions = history.data?.pages.flat() ?? [];
  async function restore() {
    if (!selected || !confirmed || !reason.trim()) return;
    setError("");
    try {
      await runNavigationGuards();
      await actions.restore(selected, reason.trim());
      setOpen(false);
      toast.success(`Задание восстановлено из версии ${selected}`);
    } catch (failure) {
      setError(errorMessage(failure));
      setConfirmed(false);
    }
  }
  return (
    <>
      <Button
        variant="secondary"
        onClick={() => {
          setSelected(task.version);
          setReason("");
          setConfirmed(false);
          setError("");
          setOpen(true);
        }}
      >
        <History size={16} />
        Версии задания
      </Button>
      <Modal
        open={open}
        onOpenChange={(value) => {
          if (!actions.pending) setOpen(value);
        }}
        title="История задания"
        description="Каждое изменение сохраняется отдельным снимком. Восстановление создаёт новую версию; последующая история и файлы остаются в архиве."
        wide
      >
        {history.isPending ? (
          <Spinner />
        ) : history.isError ? (
          <ErrorState
            error={history.error}
            retry={() => void history.refetch()}
          />
        ) : !versions.length ? (
          <EmptyState
            title="История пока пуста"
            description="Снимки появятся после обновления сервера."
          />
        ) : (
          <div className="stack">
            <Select
              label="Версия задания"
              value={selected ? String(selected) : ""}
              onValueChange={(value) => {
                setSelected(Number(value));
                setConfirmed(false);
                setError("");
              }}
              options={versions.map((version) => ({
                value: String(version.version),
                label: `Версия ${version.version}${version.version === task.version ? " · Текущая" : ""} · ${formatDate(version.recorded_at, true)}`,
              }))}
            />
            {history.hasNextPage && (
              <Button
                variant="ghost"
                busy={history.isFetchingNextPage}
                onClick={() => void history.fetchNextPage()}
              >
                Загрузить более ранние версии
              </Button>
            )}
            {snapshot.isPending ? (
              <Spinner />
            ) : snapshot.isError ? (
              <ErrorState
                error={snapshot.error}
                retry={() => void snapshot.refetch()}
              />
            ) : (
              <>
                <div className="notice">
                  <div>
                    <strong>{snapshot.data.reason}</strong>
                    <p>
                      {snapshot.data.actor === "system"
                        ? "Системное изменение"
                        : snapshot.data.actor}{" "}
                      · {formatDate(snapshot.data.recorded_at, true)}
                    </p>
                    <small>
                      Принято этапов: {snapshot.data.accepted} /{" "}
                      {snapshot.data.total} · файлов: {snapshot.data.documents}
                      {snapshot.data.restored_from
                        ? ` · Восстановлено из версии ${snapshot.data.restored_from}`
                        : ""}
                    </small>
                  </div>
                </div>
                <Snapshot task={snapshot.data.task} />
              </>
            )}
            {mentor &&
              selected !== undefined &&
              selected < task.version &&
              snapshot.data && (
                <section className="stack restore-confirmation">
                  <h3>Восстановить всё задание</h3>
                  <p className="muted">
                    Ответы, документы, срок и прогресс вернутся к выбранному
                    состоянию. Текущие участники сохранят доступ. Запущенные
                    таймеры восстановятся на паузе.
                  </p>
                  <Field label="Причина восстановления *">
                    <Textarea
                      value={reason}
                      onChange={(event) => setReason(event.target.value)}
                      maxLength={1000}
                      rows={2}
                      disabled={actions.pending}
                    />
                  </Field>
                  <label className="restore-checkbox">
                    <Input
                      type="checkbox"
                      checked={confirmed}
                      onChange={(event) => setConfirmed(event.target.checked)}
                      disabled={actions.pending}
                    />
                    Восстановить задание целиком из версии {selected}
                  </label>
                  {error && (
                    <p className="field-error" role="alert">
                      {error}
                    </p>
                  )}
                  <Button
                    busy={actions.pending}
                    disabled={!confirmed || !reason.trim()}
                    onClick={() => void restore()}
                  >
                    <RotateCcw size={16} />
                    Восстановить эту версию
                  </Button>
                </section>
              )}
          </div>
        )}
      </Modal>
    </>
  );
}
