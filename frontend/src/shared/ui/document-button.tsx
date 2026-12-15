"use client";
import { useEffect, useState } from "react";
import {
  Download,
  FileText,
  Image as ImageIcon,
  LoaderCircle,
} from "lucide-react";
import { request, errorMessage } from "@/shared/api/client";
import { Modal } from "@/shared/ui";
import {
  LocatedImage,
  LocatedPDF,
  type DocumentLocator,
} from "./located-document";
import { toast } from "sonner";

export function DocumentButton({
  path,
  name,
  className,
  locator,
}: {
  path: string;
  name: string;
  className?: string;
  locator?: DocumentLocator;
}) {
  const [open, setOpen] = useState(false),
    [url, setUrl] = useState<string>(),
    [type, setType] = useState(""),
    [text, setText] = useState(""),
    [loading, setLoading] = useState(false);
  useEffect(
    () => () => {
      if (url) URL.revokeObjectURL(url);
    },
    [url],
  );
  async function view() {
    setOpen(true);
    setLoading(true);
    try {
      const response = await request(path);
      const blob = await response.blob();
      setType(blob.type);
      setUrl(URL.createObjectURL(blob));
      if (blob.type.startsWith("text/")) setText(await blob.text());
    } catch (error) {
      toast.error(errorMessage(error));
      setOpen(false);
    } finally {
      setLoading(false);
    }
  }
  return (
    <>
      <button
        type="button"
        className={className ?? "document-link"}
        onClick={view}
      >
        <FileText size={17} />
        <span>{name}</span>
      </button>
      <Modal open={open} onOpenChange={setOpen} title={name} wide>
        {loading ? (
          <div className="loading-state">
            <LoaderCircle className="spin" />
            Открываем документ…
          </div>
        ) : (
          url && (
            <>
              <div className="document-preview">
                {type === "application/pdf" && locator ? (
                  <LocatedPDF url={url} name={name} locator={locator} />
                ) : type.startsWith("image/") && locator ? (
                  <LocatedImage url={url} name={name} locator={locator} />
                ) : type === "application/pdf" ? (
                  <iframe title={name} src={url} />
                ) : type.startsWith("image/") ? (
                  <picture>
                    <img src={url} alt={name} />
                  </picture>
                ) : type.startsWith("text/") ? (
                  <pre>{text}</pre>
                ) : (
                  <div className="empty-state">
                    <ImageIcon size={30} />
                    <p>Для этого формата доступно скачивание.</p>
                  </div>
                )}
              </div>
              <footer className="dialog-actions">
                <a
                  className="button button--secondary"
                  href={url}
                  download={name}
                >
                  <Download size={16} />
                  Скачать файл
                </a>
              </footer>
            </>
          )
        )}
      </Modal>
    </>
  );
}
