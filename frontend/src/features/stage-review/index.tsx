"use client";
import { useState } from "react";
import { CircleAlert, ClipboardCheck } from "lucide-react";
import { toast } from "sonner";
import type { Task, Stage } from "@/shared/api/types";
import { errorMessage } from "@/shared/api/client";
import { Button, Card, Field, Input, Modal, Textarea } from "@/shared/ui";
import { useReviewTimer } from "@/entities/review-workspace";
import { useTaskActions } from "@/entities/task";

export function StageReview({ task, stage }: { task: Task; stage: Stage }) {
  const actions = useTaskActions(task.id);
  const submission = stage.submissions.at(-1);
  const timer = useReviewTimer(
    task.id,
    stage.id,
    submission?.id ?? "",
    !!submission,
  );
  const findings = submission?.check.findings ?? [];
  const [decisions, setDecisions] = useState<
    Record<string, "confirm" | "dismiss">
  >({});
  const [comment, setComment] = useState(""),
    [minutes, setMinutes] = useState(""),
    [useFeedback, setUseFeedback] = useState(false),
    [choice, setChoice] = useState<"accepted" | "changes_requested" | null>(
      null,
    ),
    [error, setError] = useState("");
  const allEvaluated = findings.every((f) => decisions[f.id]);
  const hasConfirmed = findings.some((f) => decisions[f.id] === "confirm");
  const needComment = choice === "changes_requested" || hasConfirmed;
  if (!submission || stage.status !== "in_review") return null;
  async function submit() {
    if (!choice) return;
    try {
      setError("");
      await actions.review(stage.id, {
        decision: choice,
        findings: Object.fromEntries(
          findings.map((f) => [f.id, decisions[f.id]]),
        ),
        comment: comment.trim(),
        use_feedback: useFeedback,
        ...(timer.data?.timer || minutes === ""
          ? {}
          : { minutes: Number(minutes) }),
      });
      setChoice(null);
      toast.success(
        choice === "accepted" ? "Этап принят" : "Этап возвращён на доработку",
      );
    } catch (failure) {
      setError(errorMessage(failure));
    }
  }
  return (
    <Card className="review-panel">
      <div className="section-heading">
        <h2>
          <ClipboardCheck size={20} />
          Ваше решение
        </h2>
      </div>
      <p className="muted">
        Оцените каждое замечание последней отправки. Проверка ИИ помогает,
        решение принимаете вы.
      </p>
      {findings.length > 0 ? (
        <div className="finding-decisions">
          {findings.map((f, i) => (
            <fieldset className="finding-decision" key={f.id}>
              <legend>
                {i + 1}. {f.message}
              </legend>
              <div className="radio-options">
                {(["confirm", "dismiss"] as const).map((value) => (
                  <label
                    key={value}
                    className={decisions[f.id] === value ? "selected" : ""}
                  >
                    <input
                      type="radio"
                      name={`finding-${f.id}`}
                      value={value}
                      checked={decisions[f.id] === value}
                      onChange={() =>
                        setDecisions((d) => ({ ...d, [f.id]: value }))
                      }
                    />
                    {value === "confirm" ? "Подтвердить" : "Отклонить"}
                  </label>
                ))}
              </div>
            </fieldset>
          ))}
        </div>
      ) : (
        <div className="notice notice--green">
          В предварительной проверке замечаний нет.
        </div>
      )}
      <Field
        label="Комментарий стажёру"
        htmlFor="review-comment"
      >
        <Textarea
          id="review-comment"
          placeholder="Что подтвердить или исправить?"
          maxLength={6000}
          rows={4}
          value={comment}
          onChange={(e) => setComment(e.target.value)}
        />
      </Field>
      {stage.feedback_draft && (
        <label className="checkbox-row">
          <input
            type="checkbox"
            checked={useFeedback}
            onChange={(e) => setUseFeedback(e.target.checked)}
          />
          Добавить черновик обратной связи из GigaCowork
          <details>
            <summary>Посмотреть черновик</summary>
            <p>{stage.feedback_draft}</p>
          </details>
        </label>
      )}
      {!timer.isPending && !timer.isError && !timer.data?.timer && (
        <Field
          label="Время проверки, минут · необязательно"
          htmlFor="review-minutes"
        >
          <Input
            id="review-minutes"
            type="number"
            min="0"
            max="1440"
            value={minutes}
            onChange={(e) => setMinutes(e.target.value)}
          />
        </Field>
      )}
      {!allEvaluated && (
        <p className="muted small">
          Оцените все замечания, чтобы сохранить решение.
        </p>
      )}
      <div className="stack">
        <Button
          variant="secondary"
          disabled={!allEvaluated || actions.pending}
          onClick={() => setChoice("changes_requested")}
        >
          Вернуть на доработку…
        </Button>
        <Button
          disabled={!allEvaluated || actions.pending || hasConfirmed}
          onClick={() => setChoice("accepted")}
        >
          Принять этап…
        </Button>
        {hasConfirmed && (
          <p className="muted small">
            Есть подтверждённые ошибки. Верните этап на доработку с комментарием.
          </p>
        )}
      </div>
      <Modal
        open={choice !== null}
        onOpenChange={(open) => {
          if (!open && !actions.pending) setChoice(null);
        }}
        title={
          choice === "accepted"
            ? "Подтвердить принятие этапа?"
            : "Вернуть этап на доработку?"
        }
        description="Решение сохранится с отправленной версией."
      >
        {hasConfirmed && (
          <div className="notice notice--amber">
            <CircleAlert size={19} />
            <p>
              Вы подтвердили замечания:{" "}
              {Object.values(decisions).filter((d) => d === "confirm").length}.
              Укажите основание вашего решения.
            </p>
          </div>
        )}
        {needComment && (
          <Field label="Комментарий стажёру *" htmlFor="confirm-comment">
            <Textarea
              id="confirm-comment"
              value={comment}
              onChange={(e) => setComment(e.target.value)}
              maxLength={6000}
              rows={4}
            />
          </Field>
        )}
        {error && (
          <p className="field-error" role="alert">
            {error}
          </p>
        )}
        <footer className="dialog-actions">
          <Button
            variant="secondary"
            disabled={actions.pending}
            onClick={() => setChoice(null)}
          >
            Вернуться
          </Button>
          <Button
            busy={actions.pending}
            disabled={
              (needComment && !comment.trim() && !useFeedback) ||
              (minutes !== "" &&
                (!Number.isInteger(Number(minutes)) ||
                  Number(minutes) < 0 ||
                  Number(minutes) > 1440))
            }
            onClick={() => void submit()}
          >
            {choice === "accepted"
              ? "Подтвердить принятие"
              : "Вернуть с комментарием"}
          </Button>
        </footer>
      </Modal>
    </Card>
  );
}
