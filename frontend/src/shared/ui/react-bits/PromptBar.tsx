"use client";
// Adapted from React Bits Prompt Bar: controlled draft and task-document context.
// Source/license: THIRD_PARTY_NOTICES.md.
import { useLayoutEffect, useRef } from "react";
import { FileText, Plus, X } from "lucide-react";
import { Select } from "@/shared/ui/select";
import { submitMessageOnEnter } from "@/shared/lib/chat-keyboard";
import { SendGlyph } from "./SendGlyph";
import "./PromptBar.css";

export function PromptBar({
  value,
  onChange,
  documentId,
  onDocumentChange,
  sources,
  onSubmit,
  busy,
  disabled,
}: {
  value: string;
  onChange: (value: string) => void;
  documentId: string;
  onDocumentChange: (value: string) => void;
  sources: { id: string; label: string }[];
  onSubmit: () => void;
  busy: boolean;
  disabled: boolean;
}) {
  const input = useRef<HTMLTextAreaElement>(null);
  const documents = Array.from(
    new Map(sources.map((source) => [source.id, source])).values(),
  );
  const selected = documents.find((source) => source.id === documentId);
  useLayoutEffect(() => {
    const element = input.current;
    if (!element) return;
    element.style.height = "auto";
    element.style.height = `${Math.min(132, element.scrollHeight)}px`;
  }, [value]);
  const send = () => {
    if (value.trim() && !busy && !disabled) onSubmit();
  };
  const chooseDocument = (id: string) => {
    onDocumentChange(id);
    requestAnimationFrame(() => input.current?.focus({ preventScroll: true }));
  };
  return (
    <form
      className="prompt-bar"
      onSubmit={(event) => {
        event.preventDefault();
        send();
      }}
    >
      <div className="prompt-bar__field">
        {selected && (
          <div className="prompt-bar__chips">
            <span className="prompt-bar__chip" title={selected.label}>
              <FileText size={13} />
              <span className="prompt-bar__chip-name">{selected.label}</span>
              <button
                type="button"
                className="prompt-bar__chip-x"
                aria-label="Убрать документ из контекста"
                disabled={busy}
                onClick={() => chooseDocument("")}
              >
                <X size={12} />
              </button>
            </span>
          </div>
        )}
        <textarea
          ref={input}
          className="prompt-bar__input"
          aria-label="Вопрос помощнику"
          rows={2}
          maxLength={3000}
          placeholder="Спросите по заданию…"
          value={value}
          disabled={disabled || busy}
          onChange={(event) => onChange(event.target.value)}
          onKeyDown={(event) => submitMessageOnEnter(event, send)}
        />
        <div className="prompt-bar__bar">
          <Select
            label="Контекст вопроса"
            className="prompt-bar__source"
            value={documentId}
            onValueChange={chooseDocument}
            disabled={disabled || busy}
            triggerContent={<Plus size={19} />}
            options={[
              { value: "", label: "Все документы задания" },
              ...documents.map((source) => ({
                value: source.id,
                label: source.label,
              })),
            ]}
          />
          <span className="prompt-bar__context">
            {selected ? "Документ выбран" : "Документы задания"}
          </span>
          <button
            type="submit"
            className="prompt-bar__send"
            aria-label="Отправить вопрос"
            aria-busy={busy || undefined}
            disabled={!value.trim() || disabled || busy}
            title={busy ? "Помощник готовит ответ" : "Отправить вопрос"}
          >
            <SendGlyph busy={busy} />
          </button>
        </div>
      </div>
      <small className="prompt-bar__hint">
        Enter — отправить · Shift + Enter — новая строка
      </small>
    </form>
  );
}
