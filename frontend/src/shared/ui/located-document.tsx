"use client";
import { useEffect, useRef, useState } from "react";
import { Button, ErrorState, Spinner } from "@/shared/ui";

export type DocumentLocator = { page: number; rect?: number[] };
function Highlight({ rect }: { rect?: number[] }) {
  if (
    !rect ||
    rect.length !== 4 ||
    rect.some((v) => !Number.isFinite(v) || v < 0 || v > 1) ||
    rect[2] <= 0 ||
    rect[3] <= 0 ||
    rect[0] + rect[2] > 1 ||
    rect[1] + rect[3] > 1
  )
    return null;
  return (
    <div
      className="document-highlight"
      aria-label="Фрагмент, отмеченный наставником"
      style={{
        left: `${rect[0] * 100}%`,
        top: `${rect[1] * 100}%`,
        width: `${rect[2] * 100}%`,
        height: `${rect[3] * 100}%`,
      }}
    />
  );
}
export function LocatedImage({
  url,
  name,
  locator,
}: {
  url: string;
  name: string;
  locator: DocumentLocator;
}) {
  return (
    <div className="located-page">
      <picture>
        <img
          src={url}
          alt={name}
          onLoad={(event) =>
            event.currentTarget
              .closest(".located-page")
              ?.querySelector(".document-highlight")
              ?.scrollIntoView({ block: "center", inline: "nearest" })
          }
        />
      </picture>
      {locator.page === 1 && <Highlight rect={locator.rect} />}
    </div>
  );
}
export function LocatedPDF({
  url,
  name,
  locator,
}: {
  url: string;
  name: string;
  locator: DocumentLocator;
}) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const pageContainer = useRef<HTMLDivElement>(null);
  const rectKey = locator.rect?.join(",") ?? "";
  const [page, setPage] = useState(locator.page),
    [total, setTotal] = useState(0),
    [busy, setBusy] = useState(true),
    [error, setError] = useState<unknown>();
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    let cancelled = false;
    let destroy: (() => void) | undefined;
    let cancelRender: (() => void) | undefined;
    const controller = new AbortController();
    async function render() {
      setBusy(true);
      setError(undefined);
      try {
        const pdfjs = await import("pdfjs-dist");
        if (cancelled) return;
        pdfjs.GlobalWorkerOptions.workerSrc = "/pdf.worker.min.mjs";
        const buffer = await fetch(url, { signal: controller.signal }).then(
          (r) => r.arrayBuffer(),
        );
        if (cancelled) return;
        const loading = pdfjs.getDocument({
          data: new Uint8Array(buffer),
        });
        destroy = () => {
          void loading.destroy();
        };
        const document = await loading.promise;
        if (cancelled) return;
        setTotal(document.numPages);
        if (page < 1 || page > document.numPages)
          throw new Error(
            `В документе ${document.numPages} стр. Указанная страница ${page} отсутствует.`,
          );
        const pdfPage = await document.getPage(page);
        if (cancelled || !canvas.current) return;
        const viewport = pdfPage.getViewport({ scale: 1.5 });
        const element = canvas.current;
        element.width = Math.ceil(viewport.width);
        element.height = Math.ceil(viewport.height);
        const context = element.getContext("2d");
        if (!context)
          throw new Error("Не удалось открыть PDF в этом браузере.");
        const rendering = pdfPage.render({
          canvas: element,
          canvasContext: context,
          viewport,
        });
        cancelRender = () => rendering.cancel();
        await rendering.promise;
      } catch (e) {
        if (!cancelled) setError(e);
      } finally {
        if (!cancelled) setBusy(false);
      }
    }
    void render();
    return () => {
      cancelled = true;
      controller.abort();
      cancelRender?.();
      destroy?.();
    };
  }, [url, page, retry]);
  useEffect(() => {
    if (!busy && !error && page === locator.page && rectKey) {
      pageContainer.current
        ?.querySelector(".document-highlight")
        ?.scrollIntoView({ block: "center", inline: "nearest" });
    }
  }, [busy, error, page, locator.page, rectKey]);
  return (
    <div className="located-pdf stack">
      <div className="row-between">
        <Button
          variant="secondary"
          disabled={busy || page <= 1}
          onClick={() => setPage((p) => p - 1)}
        >
          Назад
        </Button>
        <span>
          Страница {page}
          {total ? ` из ${total}` : ""}
        </span>
        <Button
          variant="secondary"
          disabled={busy || !total || page >= total}
          onClick={() => setPage((p) => p + 1)}
        >
          Далее
        </Button>
      </div>
      {busy && <Spinner label="Открываем страницу PDF…" />}
      {!!error && (
        <ErrorState
          error={error}
          retry={() => {
            setPage(total && page > total ? 1 : page);
            setRetry((v) => v + 1);
          }}
        />
      )}
      <div
        ref={pageContainer}
        className="located-page"
        hidden={busy || !!error}
      >
        <canvas
          ref={canvas}
          role="img"
          aria-label={`${name}, страница ${page}`}
        />
        {page === locator.page && <Highlight rect={locator.rect} />}
      </div>
      {page === locator.page && locator.rect && (
        <p className="small muted">
          Область отмечена наставником. Координаты не получены автоматически.
        </p>
      )}
    </div>
  );
}
