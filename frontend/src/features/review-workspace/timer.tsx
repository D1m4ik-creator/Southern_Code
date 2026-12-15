"use client";
import { useEffect, useState } from "react";
import { Clock3, Pause, Play, Square, Pencil } from "lucide-react";
import { toast } from "sonner";
import { useTaskActions } from "@/entities/task";
import { elapsedLabel, useReviewTimer } from "@/entities/review-workspace";
import { errorMessage } from "@/shared/api/client";
import type { Task, Stage, Submission } from "@/shared/api/types";
import {
  Button,
  ErrorState,
  Field,
  Input,
  Modal,
  Spinner,
  Textarea,
} from "@/shared/ui";

const actionLabels = {
  start: "Запуск",
  pause: "Пауза",
  resume: "Продолжение",
  finish: "Завершение",
  adjust: "Корректировка",
};
export function ReviewTimer({
  task,
  stage,
  submission,
}: {
  task: Task;
  stage: Stage;
  submission: Submission;
}) {
  const query = useReviewTimer(task.id, stage.id, submission.id, true);
  const actions = useTaskActions(task.id);
  const [now, setNow] = useState(0),
    [adjust, setAdjust] = useState(false),
    [seconds, setSeconds] = useState(""),
    [reason, setReason] = useState("");
  const status = query.data?.timer?.status;
  useEffect(() => {
    if (status !== "running") return;
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, [status]);
  const elapsed =
    (query.data?.elapsed_seconds ?? 0) +
    (status === "running"
      ? Math.max(0, Math.floor((now - query.dataUpdatedAt) / 1000))
      : 0);
  const latest = stage.submissions.at(-1)?.id === submission.id;
  const inReview = latest && stage.status === "in_review";
  async function change(
    action: "start" | "pause" | "resume" | "finish" | "adjust",
  ) {
    try {
      await actions.workspace(
        stage.id,
        submission.id,
        "timer",
        {
          action,
          ...(action === "adjust"
            ? { seconds: Number(seconds), reason: reason.trim() }
            : {}),
        },
        "POST",
      );
      setAdjust(false);
      await query.refetch();
      toast.success(
        action === "adjust" ? "Время скорректировано" : "Таймер обновлён",
      );
    } catch (e) {
      await query.refetch();
      toast.error(errorMessage(e));
    }
  }
  return (
    <section
      className="review-timer workspace-section"
      aria-label="Таймер проверки"
    >
      <div className="row-between">
        <h3>
          <Clock3 size={17} /> Активное время
        </h3>
        <span className="muted small">
          {status === "running"
            ? "Идёт проверка"
            : status === "paused"
              ? "На паузе"
              : status === "completed"
                ? "Завершён"
                : "Не запущен"}
        </span>
      </div>
      {query.isPending ? (
        <Spinner label="Загружаем таймер…" />
      ) : query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : (
        <>
          <output
            className={`timer-clock ${status === "running" ? "is-running" : ""}`}
            aria-label="Активное время проверки"
          >
            {elapsedLabel(elapsed)}
          </output>
          <p className="muted small">
            Учитывается только активная проверка. Паузы и ожидание исключены.
          </p>
          <div className="timer-controls">
            {!status && inReview && (
              <Button
                busy={actions.pending}
                onClick={() => void change("start")}
              >
                <Play size={15} />
                Начать проверку
              </Button>
            )}
            {status === "running" && inReview && (
              <Button
                variant="secondary"
                busy={actions.pending}
                onClick={() => void change("pause")}
              >
                <Pause size={15} />
                Пауза
              </Button>
            )}
            {status === "paused" && inReview && (
              <Button
                busy={actions.pending}
                onClick={() => void change("resume")}
              >
                <Play size={15} />
                Продолжить
              </Button>
            )}
            {(status === "running" || status === "paused") && inReview && (
              <Button
                variant="secondary"
                disabled={actions.pending}
                onClick={() => void change("finish")}
              >
                <Square size={15} />
                Завершить
              </Button>
            )}
            {status && (latest || submission.review) && (
              <Button
                variant="ghost"
                disabled={actions.pending}
                onClick={() => {
                  setSeconds(String(Math.floor(elapsed)));
                  setReason("");
                  setAdjust(true);
                }}
              >
                <Pencil size={14} />
                Скорректировать
              </Button>
            )}
          </div>
          {status && (
            <p className="small muted">
              При решении по этапу время автоматически попадёт в статистику.
              Завершённый таймер нельзя возобновить.
            </p>
          )}
          {!!query.data?.timer?.events.length && (
            <details className="timer-audit">
              <summary>
                История таймера · {query.data.timer.events.length}
              </summary>
              {query.data.timer.events.map((event, i) => (
                <div key={`${event.at}:${i}`}>
                  <strong>{actionLabels[event.action]}</strong>
                  <small>
                    {event.author} ·{" "}
                    {new Date(event.at).toLocaleString("ru-RU")}
                  </small>
                  <span>
                    {elapsedLabel(event.before_seconds)} →{" "}
                    {elapsedLabel(event.after_seconds)}
                  </span>
                  {event.reason && <p>{event.reason}</p>}
                </div>
              ))}
            </details>
          )}
        </>
      )}
      <Modal
        open={adjust}
        onOpenChange={setAdjust}
        title="Скорректировать время"
        description="Причина сохранится в журнале проверки."
      >
        <form
          className="stack"
          onSubmit={(e) => {
            e.preventDefault();
            void change("adjust");
          }}
        >
          <Field label="Активное время, секунд">
            <Input
              type="number"
              required
              min={0}
              max={86400}
              step={1}
              value={seconds}
              onChange={(e) => setSeconds(e.target.value)}
            />
          </Field>
          <Field label="Причина корректировки">
            <Textarea
              required
              maxLength={1000}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
            />
          </Field>
          <Button
            type="submit"
            busy={actions.pending}
            disabled={
              !reason.trim() ||
              seconds === "" ||
              !Number.isInteger(Number(seconds)) ||
              Number(seconds) < 0 ||
              Number(seconds) > 86400
            }
          >
            Сохранить корректировку
          </Button>
        </form>
      </Modal>
    </section>
  );
}
