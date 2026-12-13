"use client";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Sparkles } from "lucide-react";
import { useDashboard, useTask, currentStage } from "@/entities/task";
import { AssistantChat } from "@/features/assistant-chat";
import { api } from "@/shared/api/client";
import type { Schema } from "@/shared/api/types";
import { Badge, Card, EmptyState, ErrorState, Spinner } from "@/shared/ui";
import { Select } from "@/shared/ui/select";

function TaskAssistant({ id }: { id: string }) {
  const task = useTask(id);
  const [selectedStage, setSelectedStage] = useState("");
  if (task.isPending) return <Spinner label="Загружаем контекст задания…" />;
  if (task.isError)
    return <ErrorState error={task.error} retry={() => void task.refetch()} />;
  const stage =
    task.data.stages.find((s) => s.id === selectedStage) ??
    currentStage(task.data);
  if (!stage)
    return (
      <EmptyState
        title="Этапов пока нет"
        description="Наставник добавит этапы к заданию."
      />
    );
  return (
    <div className="assistant-dedicated-chat">
      <Select
        label="Этап для помощника"
        value={stage.id}
        onValueChange={setSelectedStage}
        options={task.data.stages.map((s) => ({ value: s.id, label: s.title }))}
      />
      <AssistantChat key={stage.id} task={task.data} stage={stage} />
    </div>
  );
}

export function AssistantView() {
  const dashboard = useDashboard();
  const [selectedTask, setSelectedTask] = useState("");
  const health = useQuery({
    queryKey: ["assistant-health"],
    queryFn: () => api<Schema<"Health">>("/healthz"),
    staleTime: 30_000,
    refetchInterval: 30_000,
  });
  const tasks = dashboard.data?.tasks ?? [];
  const selected = tasks.find((task) => task.id === selectedTask) ?? tasks[0];
  return (
    <>
      <header className="page-header">
        <div>
          <h1>ИИ-помощник</h1>
          <p>Разберите вопрос по заданию, инструкции или документу завода.</p>
        </div>
        <Badge
          tone={health.data?.assistant === "gigachat" ? "green" : "neutral"}
        >
          <Sparkles size={14} />
          {health.isPending
            ? "Проверяем подключение"
            : health.isError
              ? "Подключение недоступно"
              : health.data?.assistant === "gigachat"
                ? "GigaChat подключён"
                : "Локальный режим"}
        </Badge>
      </header>
      {health.data?.assistant === "rules" && (
        <div className="assistant-mode-note" role="status">
          <Sparkles size={18} />
          <p>
            Сейчас помощник отвечает по встроенным правилам. Подключение
            GigaChat настраивает администратор платформы.
          </p>
        </div>
      )}
      {health.isError && (
        <ErrorState error={health.error} retry={() => void health.refetch()} />
      )}
      {dashboard.isPending ? (
        <Spinner />
      ) : dashboard.isError ? (
        <ErrorState
          error={dashboard.error}
          retry={() => void dashboard.refetch()}
        />
      ) : !selected ? (
        <Card>
          <EmptyState
            title="Заданий пока нет"
            description="Помощнику нужен контекст задания. После назначения работы здесь появятся её этапы и документы."
          />
        </Card>
      ) : (
        <div className="assistant-workspace">
          <Card className="assistant-context">
            <h2>Контекст разговора</h2>
            <p className="muted">
              Выберите задание и этап, по которому нужна помощь.
            </p>
            <Select
              label="Задание для помощника"
              value={selected.id}
              onValueChange={setSelectedTask}
              options={tasks.map((task) => ({
                value: task.id,
                label: task.subject || task.title,
              }))}
            />
            <h3>{selected.title}</h3>
            <p className="muted">
              Помощник использует инструкции и документы выбранного задания.
              Ссылки на источники появятся в ответе.
            </p>
          </Card>
          <TaskAssistant key={selected.id} id={selected.id} />
        </div>
      )}
    </>
  );
}
