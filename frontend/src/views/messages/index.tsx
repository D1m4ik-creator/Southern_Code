"use client";
import { useEffect, useRef, useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { ArrowUp, MessageCircle } from "lucide-react";
import { useSession } from "@/entities/user";
import { api, errorMessage, json } from "@/shared/api/client";
import type { Schema } from "@/shared/api/types";
import { initials, formatDate } from "@/shared/lib/utils";
import { submitMessageOnEnter } from "@/shared/lib/chat-keyboard";
import {
  Button,
  Card,
  EmptyState,
  ErrorState,
  Spinner,
  Textarea,
} from "@/shared/ui";
function Conversation({ login, name }: { login: string; name: string }) {
  const { data: user } = useSession(),
    client = useQueryClient();
  const [text, setText] = useState("");
  const key = ["messages", login];
  const bottom = useRef<HTMLDivElement>(null);
  const received = useRef(0);
  const messages = useQuery({
    queryKey: key,
    queryFn: async ({ signal }) => {
      // Only sequential GET pages advance the cursor. A POST response can have
      // a higher ID than messages which this tab has not received yet.
      let after = received.current;
      const incoming: Schema<"Messages"> = [];
      while (true) {
        const batch = await api<Schema<"Messages">>(
          `/messages/${encodeURIComponent(login)}?limit=100${after > 0 ? `&after=${after}` : ""}`,
          { signal },
        );
        incoming.push(...batch);
        const next = batch.at(-1)?.id ?? after;
        if (next <= after || batch.length < 100) {
          after = next;
          break;
        }
        after = next;
      }
      received.current = after;
      return incoming;
    },
    // Merge at completion, against the current cache, including POST responses
    // that arrived while this GET was pending.
    structuralSharing: (old, incoming) =>
      [
        ...new Map(
          [
            ...((old as Schema<"Messages">) ?? []),
            ...(incoming as Schema<"Messages">),
          ].map((m) => [m.id, m]),
        ).values(),
      ].sort((a, b) => a.id - b.id),
    refetchInterval: 4000,
    refetchIntervalInBackground: false,
  });
  const send = useMutation({
    mutationFn: (sent: string) =>
      api<Schema<"Message">>(
        `/messages/${encodeURIComponent(login)}`,
        json("POST", { text: sent.trim() }),
      ),
    onSuccess: (message, sent) => {
      setText((current) => (current === sent ? "" : current));
      client.setQueryData<Schema<"Messages">>(key, (old) =>
        [
          ...new Map([...(old ?? []), message].map((m) => [m.id, m])).values(),
        ].sort((a, b) => a.id - b.id),
      );
    },
  });
  useEffect(() => {
    bottom.current?.scrollIntoView({ behavior: "smooth", block: "nearest" });
  }, [messages.data?.length]);
  return (
    <Card className="conversation">
      <header className="conversation-header">
        <span className="avatar">{initials(name)}</span>
        <div>
          <h2>{name}</h2>
          <small className="muted">
            {user?.role === "mentor" ? "Стажёр" : "Наставник"}
          </small>
        </div>
      </header>
      <div
        className={`conversation-body ${!messages.data?.length ? "conversation-body--empty" : ""}`}
        aria-live="polite"
      >
        {messages.isPending ? (
          <Spinner />
        ) : messages.isError ? (
          <ErrorState
            error={messages.error}
            retry={() => void messages.refetch()}
          />
        ) : !messages.data.length ? (
          <EmptyState
            title="Начните разговор"
            description="Обсудите рабочий вопрос с собеседником."
          />
        ) : (
          messages.data.map((m) => (
            <article
              key={m.id}
              className={`human-message ${m.from === user?.login ? "human-message--own" : ""}`}
            >
              <p>{m.text}</p>
              <small>{formatDate(m.created_at, true)}</small>
            </article>
          ))
        )}
        {!!messages.data?.length && <div ref={bottom} />}
      </div>
      <form
        className="message-composer"
        onSubmit={(e) => {
          e.preventDefault();
          if (text.trim() && !send.isPending) send.mutate(text);
        }}
      >
        <Textarea
          aria-label="Текст сообщения"
          maxLength={4000}
          rows={2}
          placeholder="Напишите сообщение…"
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) =>
            submitMessageOnEnter(e, () => {
              if (text.trim() && !send.isPending) send.mutate(text);
            })
          }
        />
        <Button
          className="icon-button"
          type="submit"
          aria-label="Отправить сообщение"
          disabled={!text.trim()}
          busy={send.isPending}
        >
          <ArrowUp size={21} />
        </Button>
        <small className="composer-hint">
          Enter — отправить · Shift + Enter — новая строка
        </small>
        {send.isError && (
          <p className="field-error" role="alert">
            {errorMessage(send.error)}
          </p>
        )}
      </form>
    </Card>
  );
}
export function MessagesView() {
  const contacts = useQuery({
    queryKey: ["contacts"],
    queryFn: () => api<Schema<"Users">>("/contacts"),
  });
  const [selected, setSelected] = useState("");
  const current =
    contacts.data?.find((c) => c.login === selected) ?? contacts.data?.[0];
  return (
    <>
      <header className="page-header">
        <div>
          <h1>Сообщения</h1>
          <p>Личная переписка с наставником или вашими стажёрами.</p>
        </div>
      </header>
      {contacts.isPending ? (
        <Spinner />
      ) : contacts.isError ? (
        <ErrorState
          error={contacts.error}
          retry={() => void contacts.refetch()}
        />
      ) : !contacts.data.length ? (
        <Card>
          <EmptyState
            title="Собеседников пока нет"
            description="Контакты появятся после закрепления стажёра за наставником."
          />
        </Card>
      ) : (
        <div className="messages-grid">
          <Card className="contacts-list">
            <h2>
              <MessageCircle size={18} />
              Собеседники
            </h2>
            {contacts.data.map((c) => (
              <button
                className={current?.login === c.login ? "selected" : ""}
                key={c.login}
                onClick={() => setSelected(c.login)}
              >
                <span className="avatar">{initials(c.name)}</span>
                <span>
                  <strong>{c.name}</strong>
                  <small>{c.role === "mentor" ? "Наставник" : "Стажёр"}</small>
                </span>
              </button>
            ))}
          </Card>
          {current && (
            <Conversation
              key={current.login}
              login={current.login}
              name={current.name}
            />
          )}
        </div>
      )}
    </>
  );
}
