"use client";
import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { Download, FileText, Sparkles } from "lucide-react";
import { toast } from "sonner";
import { taskKey } from "@/entities/task";
import type { Task } from "@/shared/api/types";
import { request, json, errorMessage, ApiError } from "@/shared/api/client";
import { downloadResponse } from "@/shared/lib/download-response";
import { runNavigationGuards } from "@/shared/lib/navigation-guards";
import { Button, Modal } from "@/shared/ui";
import { Select } from "@/shared/ui/select";
import LatticeLoader from "@/shared/ui/react-bits/LatticeLoader";

export function TaskReport({ task }: { task: Task }) {
  const [open, setOpen] = useState(false),
    [format, setFormat] = useState("docx"),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const client = useQueryClient();
  const available = task.stages[0]?.status === "accepted";
  async function download(kind: "docx" | "pdf" | "md") {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await runNavigationGuards();
      const generated = kind !== "md";
      const response = await request(
        `/api/v1/tasks/${task.id}/${generated ? "report" : "export"}`,
        generated ? json("POST", { format: kind }) : undefined,
      );
      if (generated) {
        const type = response.headers.get("Content-Type")?.split(";")[0];
        const expected =
          kind === "pdf"
            ? "application/pdf"
            : "application/vnd.openxmlformats-officedocument.wordprocessingml.document";
        if (type !== expected)
          throw new Error(
            "Сервер вернул файл в неожиданном формате. Попробуйте ещё раз.",
          );
      }
      await downloadResponse(response, `task-${task.id}.${kind}`);
      toast.success(generated ? "Отчёт скачан" : "История скачана");
      setOpen(false);
    } catch (error) {
      if (error instanceof ApiError && error.status === 409) {
        setError(
          "Задание изменилось во время генерации. Обновляем данные — попробуйте ещё раз.",
        );
        void client.invalidateQueries({ queryKey: taskKey(task.id) });
      } else if (error instanceof ApiError && error.status === 503)
        setError("GigaChat не подключён. Можно скачать историю в Markdown.");
      else if (error instanceof ApiError && error.status === 502)
        setError(
          "GigaChat сейчас не отвечает. Повторите попытку или скачайте историю в Markdown.",
        );
      else setError(errorMessage(error));
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <Button
        variant="secondary"
        onClick={() => {
          setError("");
          setOpen(true);
        }}
      >
        <Download size={17} />
        Отчёт
      </Button>
      <Modal
        open={open}
        onOpenChange={(value) => {
          if (!busy) setOpen(value);
        }}
        title={task.completed_at ? "Итоговый отчёт" : "Промежуточный отчёт"}
        description="GigaChat составит резюме по принятым результатам. Выберите формат для скачивания."
      >
        <div className="stack">
          <Select
            label="Формат отчёта"
            value={format}
            onValueChange={setFormat}
            disabled={busy}
            options={[
              { value: "docx", label: "Word (.docx)" },
              { value: "pdf", label: "PDF (.pdf)" },
            ]}
          />
          <p className="muted">
            В отчёт войдут принятые результаты и решения наставника. Проверьте
            резюме ИИ перед использованием.
          </p>
          {!available && (
            <p className="notice" role="status">
              Отчёт станет доступен после принятия первого этапа наставником.
            </p>
          )}
          {busy && (
            <LatticeLoader
              label="Готовим файл, пожалуйста, подождите…"
              color="var(--accent)"
              fontSize={12}
            />
          )}
          {error && (
            <p className="field-error" role="alert">
              {error}
            </p>
          )}
          <Button
            busy={busy}
            disabled={!available}
            onClick={() => void download(format === "pdf" ? "pdf" : "docx")}
          >
            <Sparkles size={16} />
            Сформировать и скачать
          </Button>
          <Button
            variant="secondary"
            disabled={busy}
            onClick={() => void download("md")}
          >
            <FileText size={16} />
            Скачать историю (.md)
          </Button>
        </div>
      </Modal>
    </>
  );
}
