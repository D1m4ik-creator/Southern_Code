"use client";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Search, FileText } from "lucide-react";
import { api } from "@/shared/api/client";
import type { Schema } from "@/shared/api/types";
import {
  Badge,
  Card,
  EmptyState,
  ErrorState,
  Input,
  Spinner,
} from "@/shared/ui";
import { DocumentButton } from "@/shared/ui/document-button";
const kinds = {
  equipment: "Оборудование",
  tools: "Инструменты",
  handbook: "Справочник",
  capabilities: "Возможности завода",
} as const;
export function LibraryView() {
  const [kind, setKind] = useState<keyof typeof kinds>("equipment"),
    [search, setSearch] = useState(""),
    [submitted, setSubmitted] = useState("");
  const library = useQuery({
    queryKey: ["library"],
    queryFn: () => api<Schema<"Library">>("/library"),
  });
  const results = useQuery({
    queryKey: ["catalog", kind, submitted],
    queryFn: () =>
      api<Schema<"CatalogHits">>(
        `/catalog/${kind}?q=${encodeURIComponent(submitted)}&limit=30`,
      ),
    enabled: !!submitted.trim(),
  });
  return (
    <>
      <header className="page-header">
        <div>
          <h1>Документы завода</h1>
          <p>
            Исходные материалы, оборудование и инструмент — с привязкой к
            источнику.
          </p>
        </div>
        {library.data && (
          <Badge
            tone={library.data.assistant === "gigachat" ? "green" : "neutral"}
          >
            {library.data.assistant === "gigachat"
              ? "GigaChat подключён"
              : "Локальные правила"}
          </Badge>
        )}
      </header>
      {library.isError && (
        <ErrorState
          error={library.error}
          retry={() => void library.refetch()}
        />
      )}
      <div className="library-grid">
        <Card>
          <h2>Исходные файлы</h2>
          <p className="muted">
            Доступность определяется материалами на сервере.
          </p>
          {library.isPending ? (
            <Spinner />
          ) : library.data?.files.length ? (
            <div className="document-list">
              {library.data.files.map((file) => (
                <DocumentButton
                  key={file}
                  path={`/api/v1/library/${encodeURIComponent(file)}`}
                  name={file}
                />
              ))}
            </div>
          ) : (
            <EmptyState
              title="Файлы ещё не добавлены"
              description="Наставник или администратор может загрузить комплект материалов на сервер."
            />
          )}
        </Card>
        <Card>
          <div className="section-heading">
            <h2>Поиск по справочникам</h2>
            <FileText size={20} />
          </div>
          <div className="tabs">
            {Object.entries(kinds).map(([key, title]) => (
              <button
                key={key}
                aria-pressed={kind === key}
                className={kind === key ? "active" : ""}
                onClick={() => setKind(key as keyof typeof kinds)}
              >
                {title}
              </button>
            ))}
          </div>
          <form
            className="search-form"
            onSubmit={(e) => {
              e.preventDefault();
              setSubmitted(search.trim());
            }}
          >
            <div className="search-input">
              <Search size={17} />
              <Input
                aria-label="Поиск в справочнике"
                maxLength={140}
                placeholder="Например, SOLEX NL635ZF"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
              />
            </div>
            <button className="button" disabled={!search.trim()}>
              Найти
            </button>
          </form>
          {!submitted ? (
            <EmptyState
              title="Найдите нужное в документах"
              description="Введите обозначение, модель или ключевые слова. Результаты содержат ссылки на исходные страницы и строки."
            />
          ) : results.isPending ? (
            <Spinner label="Ищем в документах…" />
          ) : results.isError ? (
            <ErrorState
              error={results.error}
              retry={() => void results.refetch()}
            />
          ) : !results.data?.length ? (
            <EmptyState
              title="Совпадений нет"
              description="Попробуйте сократить запрос или выбрать другой справочник."
            />
          ) : (
            <div className="catalog-results">
              {results.data.map((hit, i) => (
                <article key={i}>
                  <p>{hit.text}</p>
                  <div className="row-between">
                    <small
                      className={
                        hit.source.includes("ДЕМО") ? "warning-text" : "muted"
                      }
                    >
                      {hit.source}
                    </small>
                    {hit.quantity !== undefined && (
                      <Badge>Остаток: {hit.quantity}</Badge>
                    )}
                  </div>
                </article>
              ))}
            </div>
          )}
        </Card>
      </div>
    </>
  );
}
