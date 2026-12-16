"use client";
import { useCallback, useEffect, useRef, useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import {
  Check,
  CircleAlert,
  FilePlus2,
  HelpCircle,
  Paperclip,
  Send,
  Sparkles,
  X,
} from "lucide-react";
import { toast } from "sonner";
import type { Stage, Task } from "@/shared/api/types";
import { ApiError, errorMessage } from "@/shared/api/client";
import { Button, Field, Modal, Textarea } from "@/shared/ui";
import { DocumentButton } from "@/shared/ui/document-button";
import { fileSize } from "@/shared/lib/utils";
import { registerNavigationGuard } from "@/shared/lib/navigation-guards";
import { useTaskActions } from "@/entities/task";
import CallChip from "@/shared/ui/react-bits/CallChip";

type Values = { values: string[] };
export type StageDraftBuffer = {
  stageId: string;
  restoredAt?: string;
  dirty: boolean;
  fields: { label: string; value: string }[];
};
export function StageEditor({
  task,
  stage,
  onDraftBuffer,
}: {
  task: Task;
  stage: Stage;
  onDraftBuffer?: (buffer: StageDraftBuffer) => void;
}) {
  const actions = useTaskActions(task.id);
  const [attachments, setAttachments] = useState<string[]>(
    stage.draft?.attachments ?? [],
  );
  const form = useForm<Values>({
    defaultValues: {
      values: stage.fields.map((f) => stage.draft?.fields[f.id] ?? ""),
    },
  });
  const values = useWatch({ control: form.control, name: "values" });
  const snapshot = JSON.stringify({ values, attachments });
  const latest = useRef(snapshot),
    saved = useRef(snapshot),
    inFlight = useRef<Promise<void> | null>(null),
    timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [saveState, setSaveState] = useState<
    "saved" | "dirty" | "saving" | "error"
  >("saved");
  const [error, setError] = useState<unknown>(),
    [busy, setBusy] = useState(false),
    [conflict, setConflict] = useState(false),
    [sendOpen, setSendOpen] = useState(false),
    [helpOpen, setHelpOpen] = useState(false),
    [helpText, setHelpText] = useState(stage.help ?? "");
  const saveAction = useRef(actions.save);
  const stageRef = useRef(stage);
  const bufferCallback = useRef(onDraftBuffer);
  const restoreMarker = useRef(task.restored_at);
  const [savedSignature, setSavedSignature] = useState(snapshot);
  useEffect(() => {
    saveAction.current = actions.save;
    stageRef.current = stage;
    bufferCallback.current = onDraftBuffer;
    restoreMarker.current = task.restored_at;
  }, [actions.save, stage, onDraftBuffer, task.restored_at]);
  const blocked = useRef(false);
  const flush = useCallback(async () => {
    if (timer.current) clearTimeout(timer.current);
    if (blocked.current)
      throw new Error("Сначала подтвердите работу с новой версией карточки.");
    if (inFlight.current) await inFlight.current;
    if (saved.current === latest.current) return;
    const signature = latest.current;
    const current: { values: string[]; attachments: string[] } =
      JSON.parse(signature);
    setSaveState("saving");
    const fields = Object.fromEntries(
      stageRef.current.fields.map((f, index) => [
        f.id,
        current.values[index] ?? "",
      ]),
    );
    const operation = saveAction
      .current(stageRef.current.id, fields, current.attachments)
      .then(() => {
        saved.current = signature;
        bufferCallback.current?.({
          stageId: stageRef.current.id,
          restoredAt: restoreMarker.current,
          dirty: latest.current !== signature,
          fields: stageRef.current.fields.map((field, index) => ({
            label: field.label,
            value: current.values[index] ?? "",
          })),
        });
        setSavedSignature(signature);
        setSaveState(latest.current === signature ? "saved" : "dirty");
        setError(undefined);
      })
      .catch((failure: unknown) => {
        setSaveState("error");
        setError(failure);
        if (
          failure instanceof ApiError &&
          failure.code === "version_conflict"
        ) {
          blocked.current = true;
          setConflict(true);
        }
        throw failure;
      });
    inFlight.current = operation;
    try {
      await operation;
    } finally {
      if (inFlight.current === operation) inFlight.current = null;
    }
  }, []);
  useEffect(
    () =>
      registerNavigationGuard(async () => {
        do {
          await flush();
        } while (saved.current !== latest.current);
      }),
    [flush],
  );
  useEffect(() => {
    latest.current = snapshot;
    if (saved.current === snapshot || blocked.current) return;
    setSaveState("dirty");
    if (busy) return;
    timer.current = setTimeout(() => {
      void flush().catch(() => undefined);
    }, 900);
    return () => {
      if (timer.current) clearTimeout(timer.current);
    };
  }, [snapshot, busy, flush]);
  useEffect(() => {
    const beforeUnload = (e: BeforeUnloadEvent) => {
      if (saved.current !== latest.current || inFlight.current) {
        e.preventDefault();
        e.returnValue = "";
      }
    };
    window.addEventListener("beforeunload", beforeUnload);
    return () => window.removeEventListener("beforeunload", beforeUnload);
  }, []);
  async function hint(field: string) {
    setBusy(true);
    setError(undefined);
    try {
      await flush();
      await actions.hint(stage.id, field);
    } catch (failure) {
      setError(failure);
    } finally {
      setBusy(false);
    }
  }
  async function check() {
    if (values.every((v) => !v.trim()) && !attachments.length) {
      toast.error("Заполните результат или прикрепите файл.");
      return;
    }
    if (stage.require_file && !attachments.length) {
      toast.error("Для этого этапа нужен файл результата.");
      return;
    }
    if (values.some((v) => Array.from(v).length > 3000)) {
      toast.error("В поле можно указать до 3000 символов.");
      return;
    }
    setBusy(true);
    setError(undefined);
    try {
      await flush();
      await actions.check(stage.id);
      toast.success("Предварительная проверка завершена");
    } catch (failure) {
      setError(failure);
    } finally {
      setBusy(false);
    }
  }
  async function upload(file?: File) {
    if (!file) return;
    const extension = file.name.split(".").pop()?.toLowerCase();
    if (!["pdf", "png", "jpg", "jpeg", "txt", "md"].includes(extension ?? "")) {
      toast.error("Поддерживаются PDF, PNG, JPEG, TXT и MD.");
      return;
    }
    if (file.size === 0 || file.size > 8388608) {
      toast.error("Файл должен быть непустым и не больше 8 МиБ.");
      return;
    }
    if (attachments.length >= 8) {
      toast.error("К результату можно прикрепить до 8 файлов.");
      return;
    }
    setBusy(true);
    try {
      await flush();
      const before = new Set(task.documents.map((d) => d.id));
      const result = await actions.upload(file, stage.id);
      const added = result.documents.find(
        (d) => !before.has(d.id) && d.stage_id === stage.id,
      );
      if (!added)
        throw new Error(
          "Файл загружен, но не найден в карточке. Обновите список документов.",
        );
      const next = [...attachments, added.id];
      latest.current = JSON.stringify({
        values: form.getValues("values"),
        attachments: next,
      });
      setAttachments(next);
      await flush();
      toast.success("Файл прикреплён к результату");
    } catch (failure) {
      setError(failure);
    } finally {
      setBusy(false);
    }
  }
  useEffect(() => {
    onDraftBuffer?.({
      stageId: stage.id,
      restoredAt: task.restored_at,
      dirty: snapshot !== savedSignature,
      fields: stage.fields.map((field, index) => ({
        label: field.label,
        value: values[index] ?? "",
      })),
    });
  }, [
    onDraftBuffer,
    snapshot,
    savedSignature,
    stage.id,
    stage.fields,
    task.restored_at,
    values,
  ]);
  const lastRestore = useRef(task.restored_at);
  useEffect(() => {
    if (lastRestore.current === task.restored_at) return;
    lastRestore.current = task.restored_at;
    if (saved.current !== latest.current || inFlight.current) {
      if (timer.current) clearTimeout(timer.current);
      blocked.current = true;
      setConflict(true);
      setError(
        new ApiError(
          409,
          "version_conflict",
          "Наставник восстановил предыдущую версию задания. Ваш несохранённый текст остался в форме.",
        ),
      );
      return;
    }
    const restoredValues = stage.fields.map(
      (field) => stage.draft?.fields[field.id] ?? "",
    );
    const restoredAttachments = stage.draft?.attachments ?? [];
    const signature = JSON.stringify({
      values: restoredValues,
      attachments: restoredAttachments,
    });
    saved.current = signature;
    latest.current = signature;
    setSavedSignature(signature);
    form.reset({ values: restoredValues });
    setAttachments(restoredAttachments);
    setSaveState("saved");
  }, [task.restored_at, stage, form]);
  const checked =
    stage.check && savedSignature === snapshot && saveState === "saved";
  async function send() {
    setBusy(true);
    try {
      await actions.submit(stage.id);
      setSendOpen(false);
      toast.success("Этап отправлен наставнику");
    } catch (failure) {
      setError(failure);
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <div className="stage-instruction">
        <h3>Задание и критерии приёмки</h3>
        <p className="preserve-lines">{stage.instructions}</p>
        {stage.criteria?.length ? (
          <ul className="criteria-list">
            {stage.criteria.map((criterion, i) => (
              <li key={i}>
                <Check size={14} />
                {criterion}
              </li>
            ))}
          </ul>
        ) : null}
      </div>
      <form
        className="stage-form"
        onSubmit={(e) => {
          e.preventDefault();
          void check();
        }}
      >
        <fieldset disabled={busy || conflict}>
          <div className="stack">
            {stage.fields.map((field, i) => (
              <div key={field.id} className="stack field-hints">
                <Field
                  label={`${field.label}${field.optional ? " · необязательно" : ""}`}
                  htmlFor={`field-${i}`}
                  hint={
                    task.context.sources.find((s) => s.id === field.source)
                      ?.reference
                  }
                >
                  <Textarea
                    id={`field-${i}`}
                    rows={field.optional ? 2 : 3}
                    placeholder="Опишите результат и его основание"
                    {...form.register(`values.${i}`)}
                  />
                </Field>
                {(stage.hints?.[field.id] ?? []).map((h) => (
                  <div className="notice" key={h.level}>
                    <div>
                      <strong>Подсказка {h.level} из 3</strong>
                      <p>{h.text}</p>
                      {h.reference && <small>{h.reference}</small>}
                      {h.file && (
                        <DocumentButton
                          path={`/api/v1/library/${encodeURIComponent(h.file)}`}
                          name={h.file}
                        />
                      )}
                    </div>
                  </div>
                ))}
                {(stage.hints?.[field.id]?.length ?? 0) < 3 && (
                  <Button
                    type="button"
                    variant="ghost"
                    onClick={() => void hint(field.id)}
                    disabled={
                      busy ||
                      conflict ||
                      ((stage.hints?.[field.id]?.length ?? 0) === 2 &&
                        !values[i]?.trim())
                    }
                  >
                    <HelpCircle size={15} />
                    Подсказка к полю «{field.label}» ·{" "}
                    {(stage.hints?.[field.id]?.length ?? 0) + 1}/3
                  </Button>
                )}
              </div>
            ))}
          </div>
          <section className="attachment-section">
            <div className="row-between">
              <h3>
                <Paperclip size={16} />
                Файлы результата
              </h3>
              <small className="muted">{attachments.length} из 8</small>
            </div>
            {stage.require_file && (
              <p className="muted small">
                Для этого этапа нужен хотя бы один файл.
              </p>
            )}
            {attachments.map((id) => {
              const doc = task.documents.find((d) => d.id === id);
              return (
                <div key={id} className="attachment-item">
                  <div>
                    <DocumentButton
                      path={`/api/v1/tasks/${task.id}/files/${id}`}
                      name={doc?.name ?? "Документ"}
                    />
                    {doc && (
                      <small className="muted">{fileSize(doc.size)}</small>
                    )}
                  </div>
                  <Button
                    type="button"
                    variant="ghost"
                    className="icon-button"
                    aria-label={`Убрать из результата ${doc?.name ?? "файл"}`}
                    onClick={() =>
                      setAttachments((a) => a.filter((v) => v !== id))
                    }
                  >
                    <X size={17} />
                  </Button>
                </div>
              );
            })}
            <label className="upload-zone">
              <FilePlus2 size={20} />
              <span>
                <strong>Прикрепить результат</strong>
                <small>PDF, PNG, JPEG, TXT или MD · до 8 МиБ</small>
              </span>
              <input
                type="file"
                className="sr-only"
                accept=".pdf,.png,.jpg,.jpeg,.txt,.md"
                disabled={busy || attachments.length >= 8}
                onChange={(e) => {
                  void upload(e.target.files?.[0]);
                  e.target.value = "";
                }}
              />
            </label>
          </section>
        </fieldset>
        {stage.check && !checked && (
          <div className="notice notice--amber">
            <CircleAlert size={18} />
            <span>
              Результат изменён. Перед отправкой нужна новая проверка.
            </span>
          </div>
        )}
        {checked && (
          <div
            className={`notice ${stage.check!.findings.length ? "notice--amber" : "notice--green"}`}
          >
            <Sparkles size={18} />
            <div>
              <strong>
                {stage.check!.mode === "gigachat"
                  ? "Предварительная проверка ИИ"
                  : "Проверка локальными правилами"}
              </strong>
              <p>{stage.check!.summary}</p>
              {stage.check!.notice && <small>{stage.check!.notice}</small>}
            </div>
          </div>
        )}
        {error != null && (
          <div className="notice notice--red" role="alert">
            <CircleAlert size={18} />
            <div>
              <strong>{errorMessage(error)}</strong>
              {conflict ? (
                <>
                  <p>
                    Введённый текст сохранён в форме. Проверьте обновлённую
                    карточку перед продолжением.
                  </p>
                  <Button
                    type="button"
                    variant="secondary"
                    onClick={() => {
                      actions.acknowledgeConflict();
                      blocked.current = false;
                      setConflict(false);
                      setError(undefined);
                    }}
                  >
                    Продолжить с моим черновиком
                  </Button>
                </>
              ) : (
                saveState === "error" && (
                  <Button
                    type="button"
                    variant="secondary"
                    onClick={() => void flush().catch(() => undefined)}
                  >
                    Повторить сохранение
                  </Button>
                )
              )}
            </div>
          </div>
        )}
        <div className="save-indicator">
          <CallChip
            status={
              saveState === "saved"
                ? "done"
                : saveState === "saving"
                  ? "running"
                  : saveState === "dirty"
                    ? "idle"
                    : "error"
            }
            name={
              saveState === "saved"
                ? "Черновик сохранён автоматически"
                : saveState === "saving"
                  ? "Сохраняем изменения…"
                  : saveState === "dirty"
                    ? "Есть несохранённые изменения"
                    : "Не удалось сохранить черновик"
            }
          />
        </div>
        <div className="stage-actions">
          <Button
            type="button"
            variant="ghost"
            onClick={() => setHelpOpen(true)}
            disabled={busy}
          >
            <HelpCircle size={16} />
            Нужна помощь
          </Button>
          <div>
            {checked && (
              <Button
                type="button"
                variant="secondary"
                onClick={() => void check()}
                disabled={busy || conflict}
              >
                Проверить ещё раз
              </Button>
            )}
            {checked ? (
              <Button
                type="button"
                onClick={() => setSendOpen(true)}
                disabled={busy || actions.pending || conflict}
              >
                <Send size={16} />
                Отправить наставнику
              </Button>
            ) : (
              <Button type="submit" busy={busy} disabled={conflict}>
                <Sparkles size={16} />
                Проверить результат
              </Button>
            )}
          </div>
        </div>
      </form>
      <Modal
        open={sendOpen}
        onOpenChange={setSendOpen}
        title="Отправить результат наставнику?"
        description="Сохранятся работа, вложения и предварительная проверка."
      >
        <p>
          После отправки эта версия станет доступна только для просмотра.{" "}
          {stage.check?.findings.length
            ? `Наставник также увидит замечания: ${stage.check.findings.length}.`
            : "Итоговое решение примет наставник."}
        </p>
        <footer className="dialog-actions">
          <Button
            variant="secondary"
            onClick={() => setSendOpen(false)}
            disabled={busy}
          >
            Вернуться
          </Button>
          <Button onClick={() => void send()} busy={busy}>
            Отправить результат
          </Button>
        </footer>
      </Modal>
      <Modal
        open={helpOpen}
        onOpenChange={setHelpOpen}
        title="Запросить помощь наставника"
        description="Кратко опишите, на каком шаге возникло затруднение."
      >
        <Textarea
          aria-label="Описание затруднения"
          value={helpText}
          onChange={(e) => setHelpText(e.target.value)}
          maxLength={800}
          rows={4}
        />
        <footer className="dialog-actions">
          {stage.help && (
            <Button
              variant="secondary"
              onClick={async () => {
                try {
                  await actions.help(stage.id, "");
                  setHelpOpen(false);
                  toast.success("Запрос помощи снят");
                } catch (failure) {
                  toast.error(errorMessage(failure));
                }
              }}
            >
              Снять запрос
            </Button>
          )}
          <Button
            busy={actions.pending}
            disabled={!helpText.trim()}
            onClick={async () => {
              try {
                await flush();
                await actions.help(stage.id, helpText.trim());
                setHelpOpen(false);
                toast.success("Наставник увидит ваш запрос");
              } catch (failure) {
                toast.error(errorMessage(failure));
              }
            }}
          >
            Отправить запрос
          </Button>
        </footer>
      </Modal>
    </>
  );
}
