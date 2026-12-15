"use client";
import { NavigationLink as Link } from "@/shared/ui/navigation-link";
import { runNavigationGuards } from "@/shared/lib/navigation-guards";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  Check,
  CheckCheck,
  ChevronLeft,
  FileText,
  Lock,
  MessageSquare,
  Sparkles,
} from "lucide-react";
import { toast } from "sonner";
import {
  currentStage,
  editable,
  statusLabels,
  statusTone,
  useTask,
} from "@/entities/task";
import { useSession } from "@/entities/user";
import { StageEditor } from "@/features/task-stage";
import { StageReview } from "@/features/stage-review";
import { useTaskActions } from "@/entities/task";
import { AssistantChat } from "@/features/assistant-chat";
import { ReviewTimer } from "@/features/review-workspace/timer";
import { StageEvidence } from "@/features/review-workspace/evidence";
import { SubmissionComparison } from "@/features/review-workspace/comparison";
import { TaskReport } from "@/features/task-report";
import { api, errorMessage } from "@/shared/api/client";
import type { Schema, Stage, Task } from "@/shared/api/types";
import {
  Badge,
  Button,
  Card,
  EmptyState,
  ErrorState,
  Field,
  Modal,
  Spinner,
  Textarea,
} from "@/shared/ui";
import { DocumentButton } from "@/shared/ui/document-button";
import { Select } from "@/shared/ui/select";
import { formatDate, initials } from "@/shared/lib/utils";

function Sources({ task, stage }: { task: Task; stage: Stage }) {
  const check = stage.check ?? stage.submissions.at(-1)?.check;
  if (!check?.findings.length) return null;
  return (
    <section className="findings-section">
      <div className="section-heading">
        <h3>Замечания предварительной проверки</h3>
        <Badge tone="amber">{check.findings.length}</Badge>
      </div>
      {check.findings.map((f) => {
        const source =
          check.sources?.find((s) => s.id === f.source) ??
          task.context.sources.find((s) => s.id === f.source);
        return (
          <div className="finding" key={f.id}>
            <strong>{f.message}</strong>
            {f.fragment && <blockquote>{f.fragment}</blockquote>}
            <small className="muted">
              {stage.fields.find((field) => field.id === f.field)?.label ??
                f.field}
            </small>
            {source && (
              <details className="source-citation">
                <summary>{source.reference}</summary>
                <p>{source.text}</p>
                {source.file && (
                  <DocumentButton
                    path={`/api/v1/library/${encodeURIComponent(source.file)}`}
                    name={source.file}
                  />
                )}
              </details>
            )}
          </div>
        );
      })}
    </section>
  );
}
function VersionHistory({ task, stage }: { task: Task; stage: Stage }) {
  const query = useQuery({
    queryKey: ["versions", task.id, stage.id, task.version],
    queryFn: () =>
      api<Schema<"WorkVersions">>(
        `/tasks/${task.id}/stages/${encodeURIComponent(stage.id)}/versions`,
      ),
  });
  if (query.isPending) return <Spinner label="Загружаем версии…" />;
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );
  if (!query.data.length)
    return (
      <EmptyState
        title="Отправленных версий пока нет"
        description="После отправки результат и замечания проверки появятся здесь."
      />
    );
  return (
    <div className="timeline">
      {[...query.data].reverse().map((entry) => (
        <details className="timeline-item" key={entry.submission.id}>
          <summary>
            <span className="timeline-dot" />
            <strong>Версия {entry.number}</strong>
            <span className="muted">
              {formatDate(entry.submission.submitted_at, true)}
            </span>
            <Badge
              tone={statusTone(
                entry.submission.review?.decision ?? "in_review",
              )}
            >
              {statusLabels[entry.submission.review?.decision ?? "in_review"]}
            </Badge>
          </summary>
          {entry.submission.review?.comment && (
            <blockquote>{entry.submission.review.comment}</blockquote>
          )}
          <small className="muted">
            Изменено полей: {entry.changed_fields.length} · добавлено файлов:{" "}
            {entry.added_attachments.length} · убрано:{" "}
            {entry.removed_attachments.length}
          </small>
          {Object.entries(entry.submission.work.fields).map(([id, value]) => (
            <div className="result-field" key={id}>
              <h4>{stage.fields.find((f) => f.id === id)?.label ?? id}</h4>
              <p>{value || "Не заполнено"}</p>
            </div>
          ))}
        </details>
      ))}
    </div>
  );
}
export function TaskDetailsView({
  id,
  initialStage,
  initialSubmission,
}: {
  id: string;
  initialStage?: string;
  initialSubmission?: string;
}) {
  const session = useSession();
  const query = useTask(id, session.data?.role === "mentor");
  const [selected, setSelected] = useState<string | undefined>(initialStage),
    [tab, setTab] = useState(initialSubmission ? "evidence" : "stage"),
    [chatOpen, setChatOpen] = useState(false),
    [comment, setComment] = useState(""),
    [variant, setVariant] = useState(""),
    [basis, setBasis] = useState("");
  const actions = useTaskActions(id);
  if (query.isPending) return <Spinner label="Открываем задание…" />;
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );
  const task = query.data,
    stage = task.stages.find((s) => s.id === selected) ?? currentStage(task);
  if (!stage)
    return (
      <EmptyState
        title="В задании пока нет этапов"
        description="Обратитесь к наставнику."
      />
    );
  const mentor = session.data?.role === "mentor",
    submission = stage.submissions.at(-1),
    work = submission?.work;
  const inReview = stage.status === "in_review";
  const canConfirmVariant =
    mentor &&
    task.context.id === "shaft-2" &&
    !!task.context.variants?.length &&
    stage.id === task.stages[0]?.id &&
    (editable(stage) || inReview);
  const docs = task.documents;
  async function changeSection(change: () => void) {
    try {
      await runNavigationGuards();
      change();
    } catch (error) {
      toast.error(`${errorMessage(error)} Текст остался в форме.`);
    }
  }
  return (
    <>
      <Link href="/tasks" className="back-link">
        <ChevronLeft size={16} />
        {mentor ? "Задания команды" : "Мои задания"}
        <span>/</span>
        {task.context.name}
      </Link>
      <header className="page-header task-page-header">
        <div>
          <h1>{task.title}</h1>
          <p>{task.description || task.context.name}</p>
        </div>
        <div className="header-actions">
          <Badge tone={statusTone(stage.status)}>
            {statusLabels[stage.status]}
          </Badge>
          <TaskReport task={task} />
          <Button
            variant="secondary"
            className="chat-toggle"
            onClick={() => setChatOpen(true)}
          >
            <Sparkles size={16} />
            Помощник
          </Button>
        </div>
      </header>
      {mentor && (
        <div className="task-person">
          <span className="avatar">{initials(task.trainee.name)}</span>
          <div>
            <strong>{task.trainee.name}</strong>
            <small className="muted">
              {task.context.name} · обновлено{" "}
              {formatDate(task.updated_at, true)}
            </small>
          </div>
        </div>
      )}
      <div className="workspace-grid">
        <aside className="stage-sidebar card">
          <h2>Этапы задания</h2>
          <strong>
            {task.stages.filter((s) => s.status === "accepted").length} из{" "}
            {task.stages.length} принято
          </strong>
          <div className="linear-progress">
            <i
              style={{
                width: `${task.stages.length ? (task.stages.filter((s) => s.status === "accepted").length / task.stages.length) * 100 : 0}%`,
              }}
            />
          </div>
          <nav aria-label="Этапы задания">
            {task.stages.map((s, index) => (
              <button
                key={s.id}
                className={`stage-item ${stage.id === s.id ? "stage-item--active" : ""}`}
                onClick={() =>
                  void changeSection(() => {
                    setSelected(s.id);
                    setTab("stage");
                  })
                }
                aria-current={stage.id === s.id ? "step" : undefined}
              >
                <span>
                  {s.status === "accepted" ? (
                    <Check size={17} />
                  ) : s.status === "locked" ? (
                    <Lock size={14} />
                  ) : (
                    index + 1
                  )}
                </span>
                <span>
                  <strong>{s.title}</strong>
                  <small>{statusLabels[s.status]}</small>
                </span>
              </button>
            ))}
          </nav>
          <div className="stage-mentor">
            <small>Наставник</small>
            <strong>{task.mentor.name}</strong>
            <span>Принимает ваши этапы</span>
          </div>
        </aside>
        <Card className="stage-content">
          <div className="stage-content-heading">
            <h2>
              {String(task.stages.indexOf(stage) + 1).padStart(2, "0")} /{" "}
              {stage.title}
            </h2>
            <Badge>{task.context.name}</Badge>
          </div>
          <div className="tabs" role="tablist" aria-label="Разделы этапа">
            {[
              ["stage", "Этап"],
              ["documents", `Документы · ${docs.length}`],
              ["evidence", "Доказательства"],
              ["history", `История · ${stage.submissions.length}`],
              ["comments", `Комментарии · ${stage.comments.length}`],
            ].map(([key, label]) => (
              <button
                key={key}
                role="tab"
                id={`tab-${key}`}
                aria-controls="stage-tab-panel"
                aria-selected={tab === key}
                tabIndex={tab === key ? 0 : -1}
                onClick={() => void changeSection(() => setTab(key))}
                onKeyDown={(e) => {
                  if (e.key === "ArrowRight" || e.key === "ArrowLeft") {
                    const keys = [
                      "stage",
                      "documents",
                      "evidence",
                      "history",
                      "comments",
                    ];
                    const next =
                      keys[
                        (keys.indexOf(tab) +
                          (e.key === "ArrowRight" ? 1 : keys.length - 1)) %
                          keys.length
                      ];
                    e.preventDefault();
                    void changeSection(() => {
                      setTab(next);
                      document.getElementById(`tab-${next}`)?.focus();
                    });
                  }
                }}
              >
                {label}
              </button>
            ))}
          </div>
          <div
            id="stage-tab-panel"
            role="tabpanel"
            aria-labelledby={`tab-${tab}`}
          >
            {tab === "stage" && (
              <>
                {stage.status === "locked" ? (
                  <EmptyState
                    title="Этот этап пока закрыт"
                    description="Он откроется после принятия предыдущего этапа наставником."
                  />
                ) : !mentor && editable(stage) ? (
                  <StageEditor
                    key={`${task.id}:${stage.id}`}
                    task={task}
                    stage={stage}
                  />
                ) : (
                  <>
                    <div className="stage-instruction">
                      <h3>Инструкция</h3>
                      <p className="preserve-lines">{stage.instructions}</p>
                      {stage.criteria?.map((c, i) => (
                        <p className="criterion-line" key={i}>
                          <Check size={14} />
                          {c}
                        </p>
                      ))}
                    </div>
                    {work ? (
                      <>
                        <div className="notice notice--green">
                          <CheckCheck size={19} />
                          <div>
                            <strong>
                              {inReview
                                ? mentor
                                  ? "Отправленная версия"
                                  : "Этап отправлен наставнику"
                                : "Результат сохранён"}
                            </strong>
                            <p>
                              {inReview
                                ? mentor
                                  ? "Проверьте результат, источники и каждое замечание."
                                  : "Наставник увидит результат и замечания. Решение появится в этом задании."
                                : (submission.review?.comment ??
                                  "История проверки доступна во вкладке «История».")}
                            </p>
                          </div>
                        </div>
                        {stage.fields.map((f) => (
                          <div key={f.id} className="result-field">
                            <h3>{f.label}</h3>
                            <p>{work.fields[f.id] || "Не заполнено"}</p>
                          </div>
                        ))}
                        {work.attachments?.map((fileId) => (
                          <DocumentButton
                            key={fileId}
                            path={`/api/v1/tasks/${id}/files/${fileId}`}
                            name={
                              docs.find((d) => d.id === fileId)?.name ??
                              "Вложение"
                            }
                          />
                        ))}
                      </>
                    ) : (
                      <EmptyState
                        title="Стажёр работает над результатом"
                        description="Здесь появится отправленная версия с предварительной проверкой."
                      />
                    )}
                  </>
                )}
                {(!submission || stage.check) && (
                  <Sources task={task} stage={stage} />
                )}
                {submission && (
                  <Button
                    variant="secondary"
                    onClick={() => setTab("evidence")}
                  >
                    Доказательства и оценки замечаний
                  </Button>
                )}
                {canConfirmVariant ? (
                  <div className="variant-box">
                    <h3>Подтверждение исполнения</h3>
                    <p className="muted">
                      {task.confirmed_variant
                        ? `Выбрано: ${task.confirmed_variant}`
                        : "Исполнение требует подтверждения наставником."}
                    </p>
                    <Field label="Исполнение">
                      <Select
                        label="Исполнение"
                        value={variant || task.confirmed_variant || ""}
                        onValueChange={setVariant}
                        options={[
                          { value: "", label: "Выберите исполнение" },
                          ...task.context.variants!.map((v) => ({
                            value: v,
                            label: v,
                          })),
                        ]}
                      />
                    </Field>
                    <Field label="Основание подтверждения">
                      <Textarea
                        value={basis}
                        onChange={(e) => setBasis(e.target.value)}
                        maxLength={800}
                      />
                    </Field>
                    <Button
                      variant="secondary"
                      busy={actions.pending}
                      disabled={
                        !(variant || task.confirmed_variant) || !basis.trim()
                      }
                      onClick={async () => {
                        try {
                          await actions.variant(
                            variant || task.confirmed_variant!,
                            basis,
                          );
                          toast.success("Исполнение подтверждено");
                        } catch (error) {
                          toast.error(errorMessage(error));
                        }
                      }}
                    >
                      Подтвердить исполнение
                    </Button>
                  </div>
                ) : null}
              </>
            )}
            {tab === "documents" && (
              <div className="stack">
                <h3>Источники задания</h3>
                {task.context.sources.map((s) => (
                  <details key={s.id} className="source-citation">
                    <summary>{s.reference}</summary>
                    <p>{s.text}</p>
                    {s.file && (
                      <DocumentButton
                        path={`/api/v1/library/${encodeURIComponent(s.file)}`}
                        name={s.file}
                      />
                    )}
                  </details>
                ))}
                <h3>Загруженные документы</h3>
                {docs.length ? (
                  docs.map((d) => (
                    <DocumentButton
                      key={d.id}
                      path={`/api/v1/tasks/${id}/files/${d.id}`}
                      name={d.name}
                    />
                  ))
                ) : (
                  <p className="muted">Дополнительных документов пока нет.</p>
                )}
                {mentor &&
                  !task.completed_at &&
                  !task.stages[0]?.submissions.length && (
                    <label className="upload-zone">
                      <FileText size={20} />
                      <span>
                        <strong>Добавить исходный документ</strong>
                        <small>PDF, PNG, JPEG, TXT или MD · до 8 МиБ</small>
                      </span>
                      <input
                        className="sr-only"
                        type="file"
                        accept=".pdf,.png,.jpg,.jpeg,.txt,.md"
                        disabled={actions.pending}
                        onChange={async (e) => {
                          const file = e.target.files?.[0];
                          e.target.value = "";
                          if (!file) return;
                          if (file.size > 8388608) {
                            toast.error("Размер файла — до 8 МиБ");
                            return;
                          }
                          try {
                            await actions.upload(file);
                            toast.success("Документ добавлен");
                          } catch (error) {
                            toast.error(errorMessage(error));
                          }
                        }}
                      />
                    </label>
                  )}
              </div>
            )}
            {tab === "evidence" && (
              <StageEvidence
                key={stage.id}
                task={task}
                stage={stage}
                mentor={mentor}
                initialSubmission={initialSubmission}
              />
            )}
            {tab === "history" && (
              <div className="stack">
                <SubmissionComparison
                  key={stage.id}
                  task={task}
                  stage={stage}
                />
                <h3>История отправленных версий</h3>
                <VersionHistory task={task} stage={stage} />
              </div>
            )}
            {tab === "comments" && (
              <div className="stack">
                <p className="muted">
                  Комментарии видны стажёру и наставнику и учитываются
                  помощником.
                </p>
                {stage.comments.map((c, i) => (
                  <article className="comment" key={`${c.created_at}-${i}`}>
                    <div className="row-between">
                      <strong>
                        {c.author === task.mentor.login
                          ? task.mentor.name
                          : task.trainee.name}
                      </strong>
                      <small>{formatDate(c.created_at, true)}</small>
                    </div>
                    <p>{c.text}</p>
                  </article>
                ))}
                {!stage.comments.length && (
                  <p className="muted">Обсуждения пока нет.</p>
                )}
                {stage.status !== "locked" && (
                  <form
                    onSubmit={async (e) => {
                      e.preventDefault();
                      try {
                        await actions.comment(stage.id, comment.trim());
                        setComment("");
                      } catch (error) {
                        toast.error(errorMessage(error));
                      }
                    }}
                  >
                    <Textarea
                      aria-label="Комментарий к этапу"
                      placeholder="Добавьте комментарий по результату…"
                      maxLength={3000}
                      value={comment}
                      onChange={(e) => setComment(e.target.value)}
                    />
                    <div className="dialog-actions">
                      <Button
                        type="submit"
                        busy={actions.pending}
                        disabled={!comment.trim()}
                      >
                        <MessageSquare size={16} />
                        Отправить комментарий
                      </Button>
                    </div>
                  </form>
                )}
              </div>
            )}
          </div>
        </Card>
        <aside className="workspace-right">
          {mentor && inReview && submission && (
            <Card className="review-panel">
              <ReviewTimer task={task} stage={stage} submission={submission} />
            </Card>
          )}
          {mentor && inReview ? (
            <StageReview
              key={`${stage.id}:${submission?.id}`}
              task={task}
              stage={stage}
            />
          ) : (
            <AssistantChat key={stage.id} task={task} stage={stage} />
          )}
          {mentor && inReview && (
            <Button variant="secondary" onClick={() => setChatOpen(true)}>
              <Sparkles size={16} />
              Обсудить с ИИ лично
            </Button>
          )}
        </aside>
      </div>
      <Modal
        open={chatOpen}
        onOpenChange={setChatOpen}
        title="Личный ИИ-помощник"
      >
        <AssistantChat key={stage.id} task={task} stage={stage} />
      </Modal>
    </>
  );
}
