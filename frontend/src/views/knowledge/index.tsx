"use client";
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { BookOpen, ExternalLink, Pencil, Plus, Search } from "lucide-react";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { useSession } from "@/entities/user";
import { api, errorMessage, json } from "@/shared/api/client";
import type { Schema } from "@/shared/api/types";
import { formatDate } from "@/shared/lib/utils";
import {
  Badge,
  Button,
  Card,
  EmptyState,
  ErrorState,
  Field,
  Input,
  Modal,
  Spinner,
  Textarea,
} from "@/shared/ui";
export function KnowledgeView() {
  const { data: user } = useSession(),
    client = useQueryClient();
  const [search, setSearch] = useState(""),
    [filter, setFilter] = useState(""),
    [selected, setSelected] = useState<Schema<"KnowledgeArticle"> | null>(null),
    [editor, setEditor] = useState(false),
    [editId, setEditId] = useState<Schema<"KnowledgeArticle"> | null>(null);
  const [title, setTitle] = useState(""),
    [content, setContent] = useState(""),
    [sourceTitle, setSourceTitle] = useState(""),
    [reference, setReference] = useState("");
  const query = useQuery({
    queryKey: ["knowledge", filter],
    queryFn: () =>
      api<Schema<"KnowledgeArticles">>(
        `/knowledge${filter ? `?q=${encodeURIComponent(filter)}` : ""}`,
      ),
  });
  const save = useMutation({
    mutationFn: () => {
      const body: Schema<"KnowledgeInput"> = {
        title: title.trim(),
        content: content.trim(),
        sources: [
          {
            title: sourceTitle.trim(),
            reference: reference.trim(),
            ...(editId?.sources[0]?.url ? { url: editId.sources[0].url } : {}),
          },
          ...(editId?.sources.slice(1) ?? []),
        ],
      };
      return api<Schema<"KnowledgeArticle">>(
        editId ? `/knowledge/${editId.id}` : "/knowledge",
        json(
          editId ? "PUT" : "POST",
          editId ? { ...body, version: editId.version } : body,
        ),
      );
    },
    onSuccess: () => {
      setEditor(false);
      void client.invalidateQueries({ queryKey: ["knowledge"] });
    },
  });
  function openEditor(article?: Schema<"KnowledgeArticle">) {
    setEditId(article ?? null);
    setTitle(article?.title ?? "");
    setContent(article?.content ?? "");
    setSourceTitle(article?.sources[0]?.title ?? "");
    setReference(article?.sources[0]?.reference ?? "");
    save.reset();
    setEditor(true);
  }
  return (
    <>
      <header className="page-header">
        <div>
          <h1>База знаний</h1>
          <p>Практические материалы наставника с проверяемыми источниками.</p>
        </div>
        {user?.role === "mentor" && (
          <Button onClick={() => openEditor()}>
            <Plus size={16} />
            Добавить материал
          </Button>
        )}
      </header>
      <form
        className="search-form knowledge-search"
        onSubmit={(e) => {
          e.preventDefault();
          setFilter(search.trim());
        }}
      >
        <div className="search-input">
          <Search size={17} />
          <Input
            aria-label="Поиск по базе знаний"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Название или ключевые слова"
            maxLength={140}
          />
        </div>
        <Button variant="secondary" type="submit">
          Найти
        </Button>
      </form>
      {query.isPending ? (
        <Spinner />
      ) : query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : !query.data.length ? (
        <Card>
          <EmptyState
            title="Материалов пока нет"
            description={
              filter
                ? "Попробуйте другой запрос."
                : "Наставник может добавить инструкции и полезные разборы."
            }
          />
        </Card>
      ) : (
        <div className="knowledge-grid">
          {query.data.map((article) => (
            <Card key={article.id} className="knowledge-card">
              <span className="file-icon">
                <BookOpen size={22} />
              </span>
              <small className="muted">{formatDate(article.updated_at)}</small>
              <h2>
                <button
                  className="title-button"
                  onClick={() => setSelected(article)}
                >
                  {article.title}
                </button>
              </h2>
              <p>
                {article.content.slice(0, 170)}
                {article.content.length > 170 ? "…" : ""}
              </p>
              <footer className="row-between">
                <Badge>Источников: {article.sources.length}</Badge>
                {user?.role === "mentor" && (
                  <Button variant="ghost" onClick={() => openEditor(article)}>
                    <Pencil size={14} />
                    Изменить
                  </Button>
                )}
              </footer>
            </Card>
          ))}
        </div>
      )}
      <Modal
        open={selected !== null}
        onOpenChange={(o) => {
          if (!o) setSelected(null);
        }}
        title={selected?.title ?? "Материал"}
        wide
      >
        {selected && (
          <>
            <div className="markdown">
              <Markdown remarkPlugins={[remarkGfm]}>
                {selected.content}
              </Markdown>
            </div>
            <section className="article-sources">
              <h3>Источники</h3>
              {selected.sources.map((s, i) => (
                <div key={i}>
                  <strong>{s.title}</strong>
                  <p>{s.reference}</p>
                  {s.url && /^https?:\/\//i.test(s.url) && (
                    <a
                      className="text-link"
                      href={s.url}
                      target="_blank"
                      rel="noreferrer"
                    >
                      Открыть источник
                      <ExternalLink size={14} />
                    </a>
                  )}
                </div>
              ))}
            </section>
          </>
        )}
      </Modal>
      <Modal
        open={editor}
        onOpenChange={setEditor}
        title={editId ? "Редактировать материал" : "Новый материал"}
        wide
      >
        <div className="stack">
          <Field label="Название *">
            <Input
              maxLength={180}
              value={title}
              onChange={(e) => setTitle(e.target.value)}
            />
          </Field>
          <Field label="Содержание * · поддерживается Markdown">
            <Textarea
              maxLength={20000}
              rows={10}
              value={content}
              onChange={(e) => setContent(e.target.value)}
            />
          </Field>
          <div className="two-columns">
            <Field label="Документ-источник *">
              <Input
                maxLength={300}
                value={sourceTitle}
                onChange={(e) => setSourceTitle(e.target.value)}
              />
            </Field>
            <Field label="Место в документе *">
              <Input
                maxLength={500}
                placeholder="Лист, страница, пункт"
                value={reference}
                onChange={(e) => setReference(e.target.value)}
              />
            </Field>
          </div>
          {save.isError && (
            <p className="field-error" role="alert">
              {errorMessage(save.error)}
            </p>
          )}
        </div>
        <footer className="dialog-actions">
          <Button variant="secondary" onClick={() => setEditor(false)}>
            Отмена
          </Button>
          <Button
            busy={save.isPending}
            disabled={
              !title.trim() ||
              !content.trim() ||
              !sourceTitle.trim() ||
              !reference.trim()
            }
            onClick={() => save.mutate()}
          >
            Сохранить материал
          </Button>
        </footer>
      </Modal>
    </>
  );
}
