"use client";
import { useEffect, useRef, useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { Sparkles } from "lucide-react";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { api, errorMessage, json } from "@/shared/api/client";
import type { Stage, Task, Schema } from "@/shared/api/types";
import { Badge, Button, ErrorState } from "@/shared/ui";
import { DocumentButton } from "@/shared/ui/document-button";
import { PromptBar } from "@/shared/ui/react-bits/PromptBar";
import LatticeLoader from "@/shared/ui/react-bits/LatticeLoader";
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
  const panelRef = useRef<HTMLElement>(null);
  useEffect(() => {
    const panel = panelRef.current;
    const column = panel?.closest<HTMLElement>(".workspace-right");
    if (!panel || !column) return;
    let frame = 0;
    const measure = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        if (!panel.getClientRects().length) return;
        const height = Math.max(
          0,
          window.innerHeight -
            Math.max(16, column.getBoundingClientRect().top) -
            16,
        );
        panel.style.setProperty("--chat-available-height", `${height}px`);
        panel.dataset.compact = String(height < 450);
      });
    };
    const observer = new ResizeObserver(measure);
    observer.observe(column.parentElement!);
    window.addEventListener("resize", measure);
    measure();
    return () => {
      cancelAnimationFrame(frame);
      observer.disconnect();
      window.removeEventListener("resize", measure);
    };
  }, []);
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
    <section className="assistant-panel card" ref={panelRef}>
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
        {!turns.length &&
          !history.isPending &&
          !history.isError &&
          !send.isPending && (
            <div className="chat-welcome">
              <Sparkles size={27} />
              <h3>Разберёмся вместе</h3>
              <p>
                Задайте вопрос по текущему этапу. Помощник учитывает инструкции
                и документы задания.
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
            <LatticeLoader
              label="Помощник готовит ответ…"
              color="var(--accent)"
              fontSize={11}
              cellSize={5}
            />
          </div>
        )}
      </div>
      <div className="chat-composer">
        <PromptBar
          value={question}
          onChange={setQuestion}
          documentId={documentId}
          onDocumentChange={setDocumentId}
          sources={sources}
          onSubmit={() => send.mutate()}
          busy={send.isPending}
          disabled={stage.status === "locked"}
        />
        {send.isError && (
          <p className="field-error" role="alert">
            {errorMessage(send.error)} Вопрос сохранён в поле.
          </p>
        )}
        <small className="chat-privacy">
          Диалог виден только вам. Общие комментарии находятся в задании.
        </small>
      </div>
    </section>
  );
}
