"use client";
import { useEffect, useState } from "react";
import { CalendarClock } from "lucide-react";
import { useTaskActions } from "@/entities/task";
import type { Task } from "@/shared/api/types";
import { errorMessage } from "@/shared/api/client";
import { formatDate } from "@/shared/lib/utils";
import { runNavigationGuards } from "@/shared/lib/navigation-guards";
import { Badge, Button, Field, Input, Modal } from "@/shared/ui";

function localDate(value?: string) {
  if (!value) return "";
  const date = new Date(value);
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}-${String(date.getDate()).padStart(2, "0")}T${String(date.getHours()).padStart(2, "0")}:${String(date.getMinutes()).padStart(2, "0")}`;
}
export function TaskDeadline({
  task,
  mentor,
}: {
  task: Task;
  mentor: boolean;
}) {
  const actions = useTaskActions(task.id);
  const [open, setOpen] = useState(false),
    [value, setValue] = useState(""),
    [error, setError] = useState("");
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const clock = setInterval(() => setNow(Date.now()), 30000);
    return () => clearInterval(clock);
  }, []);
  const overdue =
    !!task.due_at &&
    !task.completed_at &&
    new Date(task.due_at).getTime() < now;
  async function save() {
    setError("");
    try {
      const date = value ? new Date(value) : null;
      if (date && !Number.isFinite(date.getTime()))
        throw new Error("Укажите дату и время.");
      await runNavigationGuards();
      await actions.deadline(date?.toISOString() ?? null);
      setOpen(false);
    } catch (failure) {
      setError(errorMessage(failure));
    }
  }
  return (
    <>
      {task.due_at && (
        <Badge tone={overdue ? "amber" : "neutral"}>
          {overdue ? "Просрочено · " : "Срок · "}
          {formatDate(task.due_at, true)}
        </Badge>
      )}
      {mentor && (
        <Button
          variant="secondary"
          onClick={() => {
            setValue(localDate(task.due_at));
            setError("");
            setOpen(true);
          }}
        >
          <CalendarClock size={16} />
          {task.due_at ? "Изменить срок" : "Назначить срок"}
        </Button>
      )}
      <Modal
        open={open}
        onOpenChange={setOpen}
        title="Срок задания"
        description="Дата и время в вашем часовом поясе. Пустое поле снимает срок."
      >
        <form
          className="stack"
          onSubmit={(event) => {
            event.preventDefault();
            void save();
          }}
        >
          <Field label="Дата и время">
            <Input
              type="datetime-local"
              value={value}
              onChange={(event) => setValue(event.target.value)}
              min="2000-01-01T00:00"
              max="9999-12-31T23:59"
            />
          </Field>
          {error && (
            <p className="field-error" role="alert">
              {error}
            </p>
          )}
          <footer className="dialog-actions">
            <Button type="button" variant="ghost" onClick={() => setValue("")}>
              Снять срок
            </Button>
            <Button type="submit" busy={actions.pending}>
              Сохранить срок
            </Button>
          </footer>
        </form>
      </Modal>
    </>
  );
}
