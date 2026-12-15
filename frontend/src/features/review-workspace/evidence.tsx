"use client";
import { useState } from "react";
import { useQuery, keepPreviousData } from "@tanstack/react-query";
import { ShieldCheck, FileCheck2, Plus, SearchCheck } from "lucide-react";
import { toast } from "sonner";
import { useTaskActions } from "@/entities/task";
import { submissionURL, verdictLabels } from "@/entities/review-workspace";
import { api, errorMessage } from "@/shared/api/client";
import type { Task, Stage, Submission, Schema } from "@/shared/api/types";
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
import { formatDate } from "@/shared/lib/utils";
import { ReviewTimer } from "./timer";

type Row = Schema<"ProofEvidenceList">["items"][number];
const locatorLabels = {
  unresolved: "Источник не подтверждён",
  curated_reference: "Подготовленная карточка",
  mentor_attested: "Подтверждено наставником",
};

function AssessmentForm({
  findingId,
  existing,
  save,
  busy,
}: {
  findingId: string;
  existing?: Schema<"ProofAssessment">;
  save: (input: Schema<"ProofAssessmentInput">) => Promise<void>;
  busy: boolean;
}) {
  const [verdict, setVerdict] = useState<
      Schema<"ProofAssessmentInput">["verdict"]
    >(existing?.verdict ?? "confirm"),
    [reason, setReason] = useState(existing?.reason ?? "");
  return (
    <form
      className="stack"
      onSubmit={async (e) => {
        e.preventDefault();
        await save({ finding_id: findingId, verdict, reason: reason.trim() });
      }}
    >
      <Select
        label="Оценка замечания"
        value={verdict}
        onValueChange={(v) => setVerdict(v as typeof verdict)}
        options={Object.entries(verdictLabels).map(([value, label]) => ({
          value,
          label,
        }))}
      />
      <Field label="Основание оценки">
        <Textarea
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          required
          maxLength={2000}
          rows={2}
        />
      </Field>
      <Button
        variant="secondary"
        type="submit"
        busy={busy}
        disabled={!reason.trim()}
      >
        Опубликовать оценку
      </Button>
    </form>
  );
}
function EvidenceForm({
  task,
  row,
  save,
  busy,
}: {
  task: Task;
  row: Row;
  save: (input: Schema<"ProofEvidenceInput">) => Promise<void>;
  busy: boolean;
}) {
  const old = row.attestation;
  const [document, setDocument] = useState(old?.document_id ?? ""),
    [page, setPage] = useState(String(old?.page ?? 1)),
    [point, setPoint] = useState(old?.point ?? ""),
    [quote, setQuote] = useState(old?.quote ?? "");
  const [rect, setRect] = useState(old?.rect?.join(", ") ?? ""),
    [error, setError] = useState("");
  return (
    <form
      className="stack"
      onSubmit={async (e) => {
        e.preventDefault();
        setError("");
        let coordinates: number[] | undefined;
        if (rect.trim()) {
          coordinates = rect
            .split(/[,;\s]+/)
            .filter(Boolean)
            .map(Number);
          if (
            coordinates.length !== 4 ||
            coordinates.some((v) => !Number.isFinite(v) || v < 0 || v > 1) ||
            coordinates[2] <= 0 ||
            coordinates[3] <= 0 ||
            coordinates[0] + coordinates[2] > 1 ||
            coordinates[1] + coordinates[3] > 1
          ) {
            setError(
              "Укажите x, y, ширину и высоту через запятую. Значения от 0 до 1, область должна целиком находиться на странице.",
            );
            return;
          }
        }
        await save({
          finding_id: row.finding.id,
          document_id: document,
          page: Number(page),
          point: point.trim(),
          quote: quote.trim(),
          ...(coordinates ? { rect: coordinates } : {}),
        });
      }}
    >
      <p className="muted">
        Сначала откройте оригинал и проверьте цитату. Привязка будет
        опубликована от вашего имени и сразу видна стажёру.
      </p>
      <Select
        label="Документ задания"
        value={document}
        onValueChange={setDocument}
        options={[
          { value: "", label: "Выберите документ" },
          ...task.documents.map((d) => ({ value: d.id, label: d.name })),
        ]}
      />
      {document && (
        <DocumentButton
          path={`/api/v1/tasks/${task.id}/files/${encodeURIComponent(document)}`}
          name="Посмотреть оригинал"
        />
      )}
      <div className="comparison-selects">
        <Field label="Страница">
          <Input
            type="number"
            min={1}
            max={10000}
            step={1}
            required
            value={page}
            onChange={(e) => setPage(e.target.value)}
          />
        </Field>
        <Field label="Лист / пункт">
          <Input
            required
            maxLength={300}
            value={point}
            onChange={(e) => setPoint(e.target.value)}
            placeholder="Лист 1, п. 5"
          />
        </Field>
      </div>
      <Field label="Цитата из оригинала">
        <Textarea
          required
          maxLength={3000}
          value={quote}
          onChange={(e) => setQuote(e.target.value)}
        />
      </Field>
      <Field
        label="Область на странице · необязательно"
        hint="x, y, ширина, высота в долях страницы. Десятичный разделитель — точка, например: 0.2, 0.4, 0.6, 0.1"
        error={error}
      >
        <Input
          value={rect}
          onChange={(e) => setRect(e.target.value)}
          placeholder="0.2, 0.4, 0.6, 0.1"
        />
      </Field>
      {!task.documents.length && (
        <p className="notice notice--amber">
          В задании нет прикреплённых документов. Подготовленную карточку нельзя
          выдать за подтверждённый оригинал.
        </p>
      )}
      <Button
        type="submit"
        busy={busy}
        disabled={!document || !point.trim() || !quote.trim()}
      >
        Опубликовать привязку
      </Button>
    </form>
  );
}

function SubmissionEvidence({
  task,
  stage,
  submission,
  mentor,
}: {
  task: Task;
  stage: Stage;
  submission: Submission;
  mentor: boolean;
}) {
  const actions = useTaskActions(task.id);
  const base = submissionURL(task.id, stage.id, submission.id);
  const evidence = useQuery({
    placeholderData: keepPreviousData,
    queryKey: [
      "review-workspace",
      task.id,
      stage.id,
      submission.id,
      "evidence",
      task.version,
    ],
    queryFn: () => api<Schema<"ProofEvidenceList">>(`${base}/evidence`),
  });
  const assessments = useQuery({
    placeholderData: keepPreviousData,
    queryKey: [
      "review-workspace",
      task.id,
      stage.id,
      submission.id,
      "finding-reviews",
      task.version,
    ],
    queryFn: () =>
      api<Schema<"ProofAssessmentList">>(`${base}/finding-reviews`),
  });
  const [edit, setEdit] = useState<Row>(),
    [missed, setMissed] = useState(false),
    [field, setField] = useState(stage.fields[0]?.id ?? ""),
    [message, setMessage] = useState(""),
    [reason, setReason] = useState("");
  async function save(
    resource: string,
    body: Record<string, unknown>,
    method = "PUT",
  ) {
    try {
      await actions.workspace(stage.id, submission.id, resource, body, method);
      toast.success("Опубликовано для стажёра");
      setEdit(undefined);
      setMissed(false);
      setMessage("");
      setReason("");
    } catch (e) {
      toast.error(errorMessage(e));
    }
  }
  if (evidence.isPending || assessments.isPending)
    return <Spinner label="Загружаем доказательства и оценки…" />;
  if (evidence.isError || assessments.isError)
    return (
      <ErrorState
        error={evidence.error ?? assessments.error}
        retry={() => {
          void evidence.refetch();
          void assessments.refetch();
        }}
      />
    );
  return (
    <div className="stack">
      {mentor && (
        <p className="notice notice--amber small">
          Оценки и привязки публикуются сразу. Решение «Принять / вернуть»
          сохраняется отдельно.
        </p>
      )}
      {!evidence.data.items.length && (
        <EmptyState
          title="Замечаний в этой сдаче нет"
          description="Наставник может зафиксировать ошибку, которую система пропустила."
        />
      )}
      {evidence.data.items.map((row) => {
        const assessment = assessments.data.items.find(
          (a) => a.finding_id === row.finding.id,
        );
        return (
          <article className="evidence-card stack" key={row.finding.id}>
            <div className="row-between">
              <Badge
                tone={
                  row.locator_status === "mentor_attested" ? "green" : "amber"
                }
              >
                {locatorLabels[row.locator_status]}
              </Badge>
              <small className="muted">
                {row.finding.origin === "rules"
                  ? "Программное правило"
                  : "GigaChat"}
              </small>
            </div>
            <h3>{row.finding.message}</h3>
            <span className="muted small">
              {stage.fields.find((f) => f.id === row.finding.field)?.label ??
                row.finding.field}
            </span>
            <div className="diff-values">
              <div className="diff-before">
                <small>Ответ стажёра</small>
                <p>{row.submitted_value || "Пустое значение"}</p>
              </div>
              <div className="diff-after">
                <small>
                  {row.attestation ? "Цитата из оригинала" : "Текст источника"}
                </small>
                <p>
                  {row.attestation?.quote ??
                    row.source?.text ??
                    "Подтверждённый источник пока не указан"}
                </p>
              </div>
            </div>
            {row.source && <small>{row.source.reference}</small>}
            {row.attestation && (
              <div className="evidence-attribution">
                <ShieldCheck size={16} />
                <span>
                  Страница {row.attestation.page} · {row.attestation.point}
                  <br />
                  {row.attestation.author} ·{" "}
                  {formatDate(row.attestation.attested_at, true)}
                </span>
              </div>
            )}
            {row.locator_status === "curated_reference" && (
              <p className="small muted">
                Подготовленная карточка требований. Чтение оригинала и
                координаты фрагмента автоматически не подтверждались.
              </p>
            )}
            {row.document && (
              <details className="evidence-metadata">
                <summary>Оригинал · {row.document.name}</summary>
                <small>SHA256</small>
                <code>{row.document.sha256}</code>
              </details>
            )}
            {row.source_url && (
              <DocumentButton
                path={row.source_url}
                name={
                  row.document?.name ??
                  row.source?.reference ??
                  "Открыть источник"
                }
                locator={
                  row.attestation
                    ? { page: row.attestation.page, rect: row.attestation.rect }
                    : undefined
                }
              />
            )}
            {assessment && (
              <div className="published-assessment">
                <strong>{verdictLabels[assessment.verdict]}</strong>
                <p>{assessment.reason}</p>
                <small>
                  {assessment.author} ·{" "}
                  {formatDate(assessment.reviewed_at, true)}
                </small>
              </div>
            )}
            {mentor && (
              <details className="assessment-editor">
                <summary>
                  <SearchCheck size={16} />{" "}
                  {assessment ? "Изменить оценку" : "Оценить замечание"}
                </summary>
                <AssessmentForm
                  key={`${row.finding.id}:${assessment?.reviewed_at ?? "new"}`}
                  findingId={row.finding.id}
                  existing={assessment}
                  busy={actions.pending}
                  save={(input) => save("finding-reviews", { items: [input] })}
                />
              </details>
            )}
            {mentor && (
              <Button
                variant="ghost"
                disabled={actions.pending}
                onClick={() => setEdit(row)}
              >
                <FileCheck2 size={16} />
                {row.attestation
                  ? "Изменить привязку к оригиналу"
                  : "Подтвердить по оригиналу"}
              </Button>
            )}
          </article>
        );
      })}
      {!!assessments.data.missed_findings.length && (
        <section className="stack">
          <h3>Пропущенные системой ошибки</h3>
          {assessments.data.missed_findings.map((f) => (
            <article className="evidence-card" key={f.id}>
              <strong>
                {stage.fields.find((field) => field.id === f.field)?.label ??
                  f.field}
              </strong>
              <p>{f.message}</p>
              <blockquote>{f.reason}</blockquote>
              <small className="muted">
                {f.author} · {formatDate(f.created_at, true)}
              </small>
            </article>
          ))}
        </section>
      )}
      {mentor && (
        <Button
          variant="secondary"
          disabled={
            actions.pending ||
            assessments.data.missed_findings.length >= 100 ||
            !stage.fields.length
          }
          onClick={() => setMissed(true)}
        >
          <Plus size={16} />
          Зафиксировать пропущенную ошибку
        </Button>
      )}
      {mentor &&
        (stage.status !== "in_review" ||
          stage.submissions.at(-1)?.id !== submission.id) && (
          <ReviewTimer task={task} stage={stage} submission={submission} />
        )}
      <Modal
        open={!!edit}
        onOpenChange={(open) => {
          if (!open && !actions.pending) setEdit(undefined);
        }}
        title="Подтверждение по первоисточнику"
        wide
      >
        {edit && (
          <EvidenceForm
            key={edit.finding.id}
            task={task}
            row={edit}
            busy={actions.pending}
            save={(input) => save("evidence", { items: [input] })}
          />
        )}
      </Modal>
      <Modal
        open={missed}
        onOpenChange={setMissed}
        title="Пропущенная ошибка"
        description="Запись будет видна стажёру. Она не возвращает этап автоматически."
      >
        <form
          className="stack"
          onSubmit={(e) => {
            e.preventDefault();
            void save(
              "missed-findings",
              { field, message: message.trim(), reason: reason.trim() },
              "POST",
            );
          }}
        >
          <Select
            label="Поле этапа"
            value={field}
            onValueChange={setField}
            options={stage.fields.map((f) => ({ value: f.id, label: f.label }))}
          />
          <Field label="Что пропущено">
            <Textarea
              required
              maxLength={3000}
              value={message}
              onChange={(e) => setMessage(e.target.value)}
            />
          </Field>
          <Field label="Основание">
            <Textarea
              required
              maxLength={2000}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
            />
          </Field>
          <Button
            type="submit"
            busy={actions.pending}
            disabled={!field || !message.trim() || !reason.trim()}
          >
            Опубликовать ошибку
          </Button>
        </form>
      </Modal>
    </div>
  );
}
export function StageEvidence({
  task,
  stage,
  mentor,
  initialSubmission,
}: {
  task: Task;
  stage: Stage;
  mentor: boolean;
  initialSubmission?: string;
}) {
  const [selected, setSelected] = useState(
    initialSubmission ?? stage.submissions.at(-1)?.id ?? "",
  );
  const submission =
    stage.submissions.find((s) => s.id === selected) ??
    stage.submissions.at(-1);
  if (!submission)
    return (
      <EmptyState
        title="Нет отправленных работ"
        description="Доказательства и оценки появятся после первой сдачи."
      />
    );
  return (
    <section className="stack">
      <h3>Доказательства и качество проверки</h3>
      <Select
        label="Отправленная сдача"
        value={submission.id}
        onValueChange={setSelected}
        options={stage.submissions.map((s, i) => ({
          value: s.id,
          label: `Сдача ${i + 1} · ${formatDate(s.submitted_at, true)}`,
        }))}
      />
      <SubmissionEvidence
        key={submission.id}
        task={task}
        stage={stage}
        submission={submission}
        mentor={mentor}
      />
    </section>
  );
}
