"use client";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/shared/api/client";
import type { Task, Stage, Schema } from "@/shared/api/types";
import { stageURL } from "@/entities/review-workspace";
import { Badge, EmptyState, ErrorState, Spinner } from "@/shared/ui";
import { Select } from "@/shared/ui/select";
import { DocumentButton } from "@/shared/ui/document-button";
import { formatDate } from "@/shared/lib/utils";

export function SubmissionComparison({
  task,
  stage,
}: {
  task: Task;
  stage: Stage;
}) {
  const [to, setTo] = useState(stage.submissions.at(-1)?.id ?? ""),
    [from, setFrom] = useState(""),
    [onlyChanged, setOnlyChanged] = useState(true);
  const toIndex = stage.submissions.findIndex((s) => s.id === to);
  const previous = stage.submissions.slice(0, toIndex);
  const query = useQuery({
    queryKey: [
      "review-workspace",
      task.id,
      stage.id,
      "comparison",
      from,
      to,
      task.version,
    ],
    queryFn: () =>
      api<Schema<"ProofComparison">>(
        `${stageURL(task.id, stage.id)}/comparison?to=${encodeURIComponent(to)}${from ? `&from=${encodeURIComponent(from)}` : ""}`,
      ),
    enabled: !!to,
  });
  if (!stage.submissions.length)
    return (
      <EmptyState
        title="Сравнивать пока нечего"
        description="Сравнение появится после первой сдачи."
      />
    );
  const data = query.data;
  const target = stage.submissions.find((s) => s.id === to);
  const base = stage.submissions.find((s) => s.id === data?.from);
  const fields = [
    ...new Set([
      ...stage.fields.map((f) => f.id),
      ...Object.keys(target?.work.fields ?? {}),
      ...Object.keys(base?.work.fields ?? {}),
    ]),
  ];
  const label = (id: string) =>
    stage.fields.find((f) => f.id === id)?.label ?? id;
  const versionOptions = (subs: Stage["submissions"]) =>
    subs.map((s) => ({
      value: s.id,
      label: `Сдача ${stage.submissions.indexOf(s) + 1} · ${formatDate(s.submitted_at, true)}`,
    }));
  return (
    <section className="stack comparison-view">
      <h3>Что изменилось в работе</h3>
      <div className="comparison-selects">
        <Select
          label="Исходная сдача"
          value={from}
          onValueChange={setFrom}
          options={[
            {
              value: "",
              label: previous.length ? "Предыдущая сдача" : "До первой сдачи",
            },
            ...versionOptions(previous),
          ]}
        />
        <Select
          label="Новая сдача"
          value={to}
          onValueChange={(value) => {
            setTo(value);
            setFrom("");
          }}
          options={versionOptions(stage.submissions)}
        />
      </div>
      <label className="checkbox-row">
        <input
          type="checkbox"
          checked={onlyChanged}
          onChange={(e) => setOnlyChanged(e.target.checked)}
        />
        Только изменённые поля
      </label>
      {query.isPending ? (
        <Spinner label="Сравниваем сдачи…" />
      ) : query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : (
        data && (
          <>
            {data.previous_review && (
              <blockquote className="comparison-feedback">
                <small>
                  Предыдущее решение · {data.previous_review.author}
                </small>
                <p>{data.previous_review.comment || "Без комментария"}</p>
              </blockquote>
            )}
            {onlyChanged && !data.fields.length ? (
              <p className="muted">Поля не изменились.</p>
            ) : (
              <div className="diff-list">
                {fields
                  .filter(
                    (id) =>
                      !onlyChanged || data.fields.some((f) => f.field === id),
                  )
                  .map((id) => {
                    const change = data.fields.find((f) => f.field === id);
                    return (
                      <article className="diff-field" key={id}>
                        <div className="row-between">
                          <h4>{label(id)}</h4>
                          <Badge>
                            {change
                              ? {
                                  added: "Добавлено",
                                  modified: "Изменено",
                                  removed: "Удалено",
                                }[change.change]
                              : "Без изменений"}
                          </Badge>
                        </div>
                        <div className="diff-values">
                          <div className="diff-before">
                            <small>Было</small>
                            <p>
                              {base && Object.hasOwn(base.work.fields, id)
                                ? base.work.fields[id] || "Пустое значение"
                                : "Поле отсутствовало"}
                            </p>
                          </div>
                          <div className="diff-after">
                            <small>Стало</small>
                            <p>
                              {target && Object.hasOwn(target.work.fields, id)
                                ? target.work.fields[id] || "Пустое значение"
                                : "Поле отсутствует"}
                            </p>
                          </div>
                        </div>
                      </article>
                    );
                  })}
              </div>
            )}
            <div className="comparison-files">
              <h4>
                Вложения · +{data.added_attachments.length} / −
                {data.removed_attachments.length}
              </h4>
              {[
                ["Добавлено", data.added_attachments],
                ["Удалено", data.removed_attachments],
              ].map(([title, ids]) => (
                <div key={String(title)}>
                  {(ids as string[]).map((id) => (
                    <DocumentButton
                      key={id}
                      path={`/api/v1/tasks/${task.id}/files/${encodeURIComponent(id)}`}
                      name={`${title}: ${task.documents.find((d) => d.id === id)?.name ?? "Вложение"}`}
                    />
                  ))}
                </div>
              ))}
            </div>
            {!!data.comments.length && (
              <div className="stack">
                <h4>Обсуждение между сдачами</h4>
                {data.comments.map((c, i) => (
                  <article className="comment" key={`${c.created_at}:${i}`}>
                    <small>
                      {c.author} · {formatDate(c.created_at, true)}
                    </small>
                    <p>{c.text}</p>
                  </article>
                ))}
              </div>
            )}
          </>
        )
      )}
    </section>
  );
}
