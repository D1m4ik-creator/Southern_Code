"use client";
import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { FilePlus2, History, Search } from "lucide-react";
import { toast } from "sonner";
import { currentStage, editable, useTaskActions } from "@/entities/task";
import { useSession } from "@/entities/user";
import { api, errorMessage, json } from "@/shared/api/client";
import type { Schema, Task } from "@/shared/api/types";
import { formatDate } from "@/shared/lib/utils";
import {
  Button,
  Badge,
  EmptyState,
  ErrorState,
  Field,
  Input,
  Modal,
  Spinner,
} from "@/shared/ui";
import { Select } from "@/shared/ui/select";
import { DocumentButton, DocumentDownload } from "@/shared/ui/document-button";

type Document = Schema<"Document">;
type Location = {
  status: "matched" | "not_found" | "unavailable";
  sha256: string;
  notice?: string;
  matches: {
    method: string;
    page: number;
    quote: string;
    point?: string;
    rect: number[];
    confidence: number;
  }[];
};
const filePath = (task: Task, document: Document) =>
  `/api/v1/tasks/${encodeURIComponent(task.id)}/files/${encodeURIComponent(document.id)}`;

function DrawingSearch({ task, document }: { task: Task; document: Document }) {
  const [open, setOpen] = useState(false),
    [query, setQuery] = useState(""),
    [page, setPage] = useState("1");
  const search = useMutation({
    mutationFn: () =>
      api<Location>(
        `${filePath(task, document)}/locate`,
        json("POST", { query: query.trim(), page: Number(page) }),
      ),
  });
  return (
    <>
      <Button variant="ghost" onClick={() => setOpen(true)}>
        <Search size={15} />
        Найти на чертеже
      </Button>
      <Modal
        open={open}
        onOpenChange={setOpen}
        title={`Поиск · ${document.name}`}
        description="Поиск точной фразы на одной странице. Результат OCR требует проверки по документу."
      >
        <form
          className="stack"
          onSubmit={(event) => {
            event.preventDefault();
            search.mutate();
          }}
        >
          <fieldset className="stack" disabled={search.isPending}>
            <Field label="Фраза из документа">
              <Input
                value={query}
                onChange={(event) => {
                  setQuery(event.target.value);
                  search.reset();
                }}
                maxLength={200}
                required
              />
            </Field>
            <Field label="Страница">
              <Input
                type="number"
                value={page}
                onChange={(event) => {
                  setPage(event.target.value);
                  search.reset();
                }}
                min={1}
                max={10000}
                required
              />
            </Field>
          </fieldset>
          <Button
            type="submit"
            busy={search.isPending}
            disabled={!query.trim()}
          >
            Найти фрагмент
          </Button>
        </form>
        {search.isError && (
          <ErrorState error={search.error} retry={() => search.mutate()} />
        )}
        {search.data && (
          <div className="stack" aria-live="polite">
            {search.data.notice && (
              <p className="muted">{search.data.notice}</p>
            )}
            {!search.data.matches.length && (
              <EmptyState
                title={
                  search.data.status === "unavailable"
                    ? "Распознавание недоступно"
                    : "Фраза не найдена"
                }
                description="Попробуйте более короткую фразу или другую страницу."
              />
            )}
            {search.data.matches.map((match, index) => (
              <article className="finding" key={index}>
                <Badge>
                  {match.method === "verified_sha256"
                    ? "Проверенная область документа"
                    : `Локальное OCR · ${Math.round(match.confidence * 100)}% распознавания`}
                </Badge>
                <blockquote>{match.quote}</blockquote>
                <DocumentButton
                  path={filePath(task, document)}
                  name={`Открыть фрагмент · страница ${match.page}`}
                  locator={{ page: match.page, rect: match.rect }}
                />
              </article>
            ))}
            <small className="muted document-hash">
              SHA256: {search.data.sha256}
            </small>
          </div>
        )}
      </Modal>
    </>
  );
}

function RevisionHistory({
  task,
  document,
  active,
}: {
  task: Task;
  document: Document;
  active: string[];
}) {
  const [open, setOpen] = useState(false);
  const history = useQuery({
    queryKey: ["document-revisions", task.id, document.id, task.version],
    queryFn: ({ signal }) =>
      api<{ root_id: string; items: Document[] }>(
        `${filePath(task, document)}/revisions`,
        { signal },
      ),
    enabled: open,
  });
  return (
    <>
      <Button variant="ghost" onClick={() => setOpen(true)}>
        <History size={15} />
        История редакций
      </Button>
      <Modal
        open={open}
        onOpenChange={setOpen}
        title={`Редакции · ${document.name}`}
      >
        {history.isPending ? (
          <Spinner />
        ) : history.isError ? (
          <ErrorState
            error={history.error}
            retry={() => void history.refetch()}
          />
        ) : (
          <div className="stack">
            {[...history.data.items].reverse().map((item) => (
              <article className="finding" key={item.id}>
                <strong>{item.revision || "Исходная редакция"}</strong>
                <small className="muted">
                  {item.author} · {formatDate(item.created_at, true)}
                  {active.includes(item.id)
                    ? " · Текущая редакция"
                    : " · Архивная редакция"}
                </small>
                <div className="document-actions">
                  <DocumentButton
                    path={filePath(task, item)}
                    name={item.name}
                  />
                  <DocumentDownload
                    path={filePath(task, item)}
                    name={item.name}
                  />
                </div>
                <small className="muted document-hash">
                  SHA256: {item.sha256}
                </small>
              </article>
            ))}
          </div>
        )}
      </Modal>
    </>
  );
}

export function TaskDocuments({ task }: { task: Task }) {
  const { data: user } = useSession();
  const actions = useTaskActions(task.id);
  const [uploadOpen, setUploadOpen] = useState(false),
    [replaces, setReplaces] = useState<Document>(),
    [revision, setRevision] = useState(""),
    [file, setFile] = useState<File>(),
    [error, setError] = useState("");
  const [view, setView] = useState("latest");
  const archive = useQuery({
    queryKey: ["document-history", task.id, task.version],
    queryFn: ({ signal }) =>
      api<Schema<"DocumentHistory">>(`/tasks/${task.id}/document-history`, {
        signal,
      }),
  });
  const all = archive.data?.items ?? task.documents;
  const current = currentStage(task);
  const canUpload = !!current && !task.completed_at && all.length < 48;
  const canAdd =
    canUpload &&
    user?.role === "mentor" &&
    editable(current!) &&
    !task.stages[0]?.submissions.length;
  const last = task.documents.filter(
    (document) =>
      !task.documents.some((next) => next.supersedes === document.id),
  );
  const active =
    archive.data?.active_ids ?? last.map((document) => document.id);
  const visible =
    view === "all"
      ? [...all].reverse()
      : all.filter((document) => active.includes(document.id));
  function begin(document?: Document) {
    setReplaces(document);
    setRevision("");
    setFile(undefined);
    setError("");
    setUploadOpen(true);
  }
  async function upload() {
    if (!file) return;
    if (file.size === 0 || file.size > 8388608) {
      setError("Нужен непустой файл до 8 МиБ.");
      return;
    }
    setError("");
    try {
      const result = await actions.upload(
        file,
        replaces?.stage_id,
        revision.trim(),
        replaces?.id,
      );
      // Only a mutable draft follows a trainee's new revision. Submitted versions
      // retain their original file IDs and bytes.
      if (replaces?.stage_id) {
        const stage = result.stages.find(
          (stage) => stage.id === replaces.stage_id,
        );
        const added = result.documents.find(
          (document) => document.supersedes === replaces.id,
        );
        if (
          stage?.draft &&
          added &&
          stage.draft.attachments?.includes(replaces.id)
        )
          await actions.save(
            stage.id,
            stage.draft.fields,
            (stage.draft.attachments ?? []).map((id) =>
              id === replaces.id ? added.id : id,
            ),
          );
      }
      setUploadOpen(false);
      toast.success(
        replaces ? "Новая редакция загружена" : "Документ добавлен",
      );
    } catch (failure) {
      setError(errorMessage(failure));
    }
  }
  return (
    <section className="stack task-documents">
      <div className="row-between document-history-toolbar">
        <h3>Загруженные документы · {all.length}</h3>
        <Select
          label="Редакции документов"
          value={view}
          onValueChange={setView}
          options={[
            { value: "latest", label: "Текущие редакции" },
            { value: "all", label: "Все редакции" },
          ]}
        />
      </div>
      <p className="muted small">
        Для обновления файла используйте «Новая редакция». Предыдущие файлы
        сохраняются, включая файлы из состояний до отката задания.
      </p>
      {archive.isError && (
        <ErrorState
          error={archive.error}
          retry={() => void archive.refetch()}
        />
      )}
      {!all.length && (
        <p className="muted">Дополнительных документов пока нет.</p>
      )}
      {visible.map((document) => {
        const own = document.author === user?.login;
        const canRevise =
          canUpload &&
          active.includes(document.id) &&
          own &&
          (document.stage_id
            ? current?.id === document.stage_id && editable(current)
            : user?.role === "mentor" &&
              (editable(current!) || current?.status === "in_review"));
        return (
          <article className="finding document-entry" key={document.id}>
            <DocumentButton
              path={filePath(task, document)}
              name={document.name}
            />
            <div className="row-between">
              <small className="muted">
                {document.stage_id ? "Результат этапа" : "Исходный документ"} ·{" "}
                {document.author}
              </small>
              <Badge tone={active.includes(document.id) ? "green" : "neutral"}>
                {document.revision || "Исходная редакция"} ·{" "}
                {active.includes(document.id) ? "Текущая" : "Архивная"}
              </Badge>
            </div>
            <div className="document-actions">
              <RevisionHistory
                task={task}
                document={document}
                active={active}
              />
              <DocumentDownload
                path={filePath(task, document)}
                name={document.name}
              />
              {(document.content_type === "application/pdf" ||
                document.content_type.startsWith("image/")) &&
                task.documents.some(
                  (current) => current.id === document.id,
                ) && <DrawingSearch task={task} document={document} />}
              {canRevise && (
                <Button variant="secondary" onClick={() => begin(document)}>
                  <FilePlus2 size={15} />
                  Новая редакция
                </Button>
              )}
            </div>
          </article>
        );
      })}
      {canAdd && (
        <Button variant="secondary" onClick={() => begin()}>
          <FilePlus2 size={16} />
          Добавить исходный документ
        </Button>
      )}
      <Modal
        open={uploadOpen}
        onOpenChange={(open) => {
          if (!actions.pending) setUploadOpen(open);
        }}
        title={replaces ? "Новая редакция документа" : "Исходный документ"}
        description={
          replaces
            ? "Старый файл останется в истории и отправленных работах."
            : "PDF, PNG, JPEG, TXT или MD · до 8 МиБ"
        }
      >
        <form
          className="stack"
          onSubmit={(event) => {
            event.preventDefault();
            void upload();
          }}
        >
          <Field label={replaces ? "Название редакции *" : "Название редакции"}>
            <Input
              value={revision}
              onChange={(event) => setRevision(event.target.value)}
              maxLength={100}
              required={!!replaces}
              disabled={actions.pending}
            />
          </Field>
          <Field label="Файл *">
            <Input
              key={`${replaces?.id ?? "new"}:${uploadOpen}`}
              type="file"
              accept=".pdf,.png,.jpg,.jpeg,.txt,.md"
              onChange={(event) => setFile(event.target.files?.[0])}
              required
              disabled={actions.pending}
            />
          </Field>
          {error && (
            <p role="alert" className="field-error">
              {error}
            </p>
          )}
          <footer className="dialog-actions">
            <Button
              type="submit"
              busy={actions.pending}
              disabled={!file || (!!replaces && !revision.trim())}
            >
              Загрузить документ
            </Button>
          </footer>
        </form>
      </Modal>
    </section>
  );
}
