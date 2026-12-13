"use client";
import { useEffect, useRef, useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { ArrowUp, Sparkles } from "lucide-react";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { api, errorMessage, json } from "@/shared/api/client";
import type { Stage, Task, Schema } from "@/shared/api/types";
import { Badge, Button, ErrorState, Textarea } from "@/shared/ui";
import { DocumentButton } from "@/shared/ui/document-button";
import { Select } from "@/shared/ui/select";
import { submitMessageOnEnter } from "@/shared/lib/chat-keyboard";
export function AssistantChat({ task, stage }: { task: Task; stage: Stage }) {
  const [question, setQuestion] = useState(""),
    [documentId, setDocumentId] = useState("");
  const client = useQueryClient();
  const path = `/tasks/${task.id}/stages/${encodeURIComponent(stage.id)}/chat`;
  const key = ["ai-chat", task.id, stage.id];
  const history = useInfiniteQuery({
    queryKey: key,
    initialPageParam: undefined as number | undefined,
    queryFn: ({ pageParam }) =>
      api<Schema<"Turns">>(
        `${path}?limit=20${pageParam ? `&before=${pageParam}` : ""}`,
      ),
    getNextPageParam: (last) =>
      last.length === 20 ? Math.min(...last.map((t) => t.id)) : undefined,
  });
  const send = useMutation({
    mutationFn: () =>
      api<Schema<"Turn">>(
        path,
        json("POST", {
          question: question.trim(),
          ...(documentId ? { document_id: documentId } : {}),
        }),
      ),
    onSuccess: () => {
      setQuestion("");
      void client.invalidateQueries({ queryKey: key });
    },
  });
  const turns = history.data?.pages.flat().sort((a, b) => a.id - b.id) ?? [];
  const messagesRef = useRef<HTMLDivElement>(null);
  const lastTurnId = turns.at(-1)?.id;
  useEffect(() => {
    const element = messagesRef.current;
    if (element) element.scrollTop = element.scrollHeight;
  }, [lastTurnId, send.isPending]);
  const sources = [
    ...task.context.sources.map((s) => ({ id: s.id, label: s.reference })),
    ...task.documents.map((d) => ({ id: d.id, label: d.name })),
  ];
  return (
    <section className="assistant-panel card">
      <header className="assistant-header">
        <span className="file-icon">
          <Sparkles size={17} />
        </span>
        <div>
          <h2>ИИ-помощник</h2>
          <small className="muted">Личный диалог · {stage.title}</small>
        </div>
      </header>
      <div
        className="chat-messages"
        ref={messagesRef}
        aria-live="polite"
        aria-busy={send.isPending}
      >
        {history.hasNextPage && (
          <Button
            variant="ghost"
            onClick={() => void history.fetchNextPage()}
            busy={history.isFetchingNextPage}
          >
            Предыдущие сообщения
          </Button>
        )}
        {history.isError && (
          <ErrorState
            error={history.error}
            retry={() => void history.refetch()}
          />
        )}
        {!turns.length && !history.isPending && !history.isError && (
          <div className="chat-welcome">
            <Sparkles size={27} />
            <h3>Разберёмся вместе</h3>
            <p>
              Задайте вопрос по текущему этапу. Помощник учитывает инструкции и
              документы задания.
            </p>
            <button
              className="suggestion"
              onClick={() =>
                setQuestion("Как обосновать результат этого этапа?")
              }
            >
              Как обосновать результат?
            </button>
          </div>
        )}
        {turns.map((turn) => (
          <div className="chat-turn" key={turn.id}>
            <div className="chat-question">{turn.question}</div>
            <div className="chat-answer">
              <div className="row-between">
                <strong>
                  {turn.mode === "gigachat" ? "GigaChat" : "Локальная справка"}
                </strong>
                <Badge>{turn.mode === "gigachat" ? "ИИ" : "Правила"}</Badge>
              </div>
              <div className="markdown">
                <Markdown remarkPlugins={[remarkGfm]}>{turn.answer}</Markdown>
              </div>
              {turn.sources.map((s) => (
                <details className="source-citation" key={s.id}>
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
            </div>
          </div>
        ))}
        {send.isPending && (
          <div className="chat-thinking">
            <span className="thinking-dots">•••</span>Помощник готовит ответ…
          </div>
        )}
      </div>
      <form
        className="chat-composer"
        onSubmit={(e) => {
          e.preventDefault();
          if (question.trim() && !send.isPending && stage.status !== "locked")
            send.mutate();
        }}
      >
        <Select
          label="Контекст вопроса"
          value={documentId}
          onValueChange={setDocumentId}
          options={[
            { value: "", label: "Все документы задания" },
            ...Array.from(
              new Map(
                sources.map((source) => [
                  source.id,
                  { value: source.id, label: source.label },
                ]),
              ).values(),
            ),
          ]}
        />
        <Textarea
          aria-label="Вопрос помощнику"
          placeholder="Вопрос по текущему этапу…"
          maxLength={3000}
          value={question}
          onChange={(e) => setQuestion(e.target.value)}
          onKeyDown={(e) =>
            submitMessageOnEnter(e, () => {
              if (
                question.trim() &&
                !send.isPending &&
                stage.status !== "locked"
              )
                send.mutate();
            })
          }
        />
        <div className="chat-composer-actions">
          <small className="muted">
            Enter — отправить
            <br />
            Shift + Enter — новая строка
          </small>
          <Button
            type="submit"
            className="icon-button"
            aria-label="Отправить вопрос"
            busy={send.isPending}
            disabled={!question.trim() || stage.status === "locked"}
          >
            <ArrowUp size={19} />
          </Button>
        </div>
        {send.isError && (
          <p className="field-error" role="alert">
            {errorMessage(send.error)} Вопрос сохранён в поле.
          </p>
        )}
        <small className="chat-privacy">
          Диалог виден только вам. Общие комментарии находятся в задании.
        </small>
      </form>
    </section>
  );
}
