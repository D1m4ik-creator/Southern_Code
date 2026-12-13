"use client";
import Link from "next/link";
import { useState } from "react";
import { useRouter } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Controller, useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Check, ChevronLeft, Plus, Sparkles, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { useSession } from "@/entities/user";
import { taskKey } from "@/entities/task";
import { api, errorMessage, json } from "@/shared/api/client";
import type { Schema, Task } from "@/shared/api/types";
import { Select } from "@/shared/ui/select";
import {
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
const schema = z.object({
  title: z.string().trim().min(1, "Введите название.").max(180),
  description: z.string().max(4000),
  trainee: z.string().min(1, "Выберите стажёра."),
  template_id: z.string().min(1, "Выберите шаблон."),
});
type Values = z.infer<typeof schema>;
type Step = {
  title: string;
  instructions: string;
  criteria: string;
  require_file: boolean;
};
const blankStep = (): Step => ({
  title: "",
  instructions: "",
  criteria: "",
  require_file: false,
});
export function CreateTaskView() {
  const { data: user } = useSession(),
    router = useRouter(),
    client = useQueryClient();
  const templates = useQuery({
    queryKey: ["templates"],
    queryFn: () => api<Schema<"Templates">>("/templates"),
    enabled: user?.role === "mentor",
  });
  const trainees = useQuery({
    queryKey: ["trainees"],
    queryFn: () => api<Schema<"Users">>("/trainees"),
    enabled: user?.role === "mentor",
  });
  const form = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: { title: "", description: "", trainee: "", template_id: "" },
  });
  const templateId = useWatch({ control: form.control, name: "template_id" }),
    template = templates.data?.find((t) => t.id === templateId);
  const [templateOpen, setTemplateOpen] = useState(false),
    [templateName, setTemplateName] = useState(""),
    [department, setDepartment] = useState(""),
    [steps, setSteps] = useState<Step[]>([blankStep()]);
  const create = useMutation({
    mutationFn: (values: Values) => api<Task>("/tasks", json("POST", values)),
    onSuccess: (task) => {
      client.setQueryData(taskKey(task.id), task);
      void client.invalidateQueries({ queryKey: ["dashboard"] });
      toast.success("Задание назначено стажёру");
      router.push(`/tasks/${task.id}`);
    },
  });
  const createTemplate = useMutation({
    mutationFn: () =>
      api<Schema<"Template">>(
        "/templates",
        json("POST", {
          name: templateName.trim(),
          department: department.trim(),
          steps: steps.map((s) => ({
            ...s,
            title: s.title.trim(),
            instructions: s.instructions.trim(),
            criteria: s.criteria
              .split("\n")
              .map((line) => line.trim())
              .filter(Boolean),
          })),
        } satisfies Schema<"TemplateInput">),
      ),
    onSuccess: (result) => {
      client.setQueryData<Schema<"Templates">>(["templates"], (old) => [
        ...(old ?? []),
        result,
      ]);
      form.setValue("template_id", result.id);
      setTemplateOpen(false);
      toast.success("Шаблон создан");
    },
  });
  if (user?.role !== "mentor")
    return (
      <EmptyState
        title="Назначение доступно наставнику"
        description="Ваши задания находятся в рабочем пространстве."
        action={
          <Link className="button" href="/tasks">
            К заданиям
          </Link>
        }
      />
    );
  if (templates.isPending || trainees.isPending)
    return <Spinner label="Загружаем шаблоны и стажёров…" />;
  if (templates.isError || trainees.isError)
    return (
      <ErrorState
        error={templates.error ?? trainees.error}
        retry={() => {
          void templates.refetch();
          void trainees.refetch();
        }}
      />
    );
  return (
    <>
      <Link className="back-link" href="/tasks">
        <ChevronLeft size={16} />
        Задания команды
      </Link>
      <header className="page-header">
        <div>
          <h1>Новое задание</h1>
          <p>
            Выберите стажёра и шаблон — этапы и критерии сохранятся с заданием.
          </p>
        </div>
      </header>
      <form
        onSubmit={form.handleSubmit((v) => create.mutate(v))}
        className="assignment-grid"
        noValidate
      >
        <Card className="assignment-form">
          <h2>Основное</h2>
          <Field
            label="Название задания *"
            htmlFor="task-title"
            error={form.formState.errors.title?.message}
          >
            <Input
              id="task-title"
              placeholder="Например, технология изготовления вала"
              maxLength={180}
              {...form.register("title")}
            />
          </Field>
          <Field
            label="Описание"
            htmlFor="task-description"
            error={form.formState.errors.description?.message}
          >
            <Textarea
              id="task-description"
              placeholder="Что нужно получить в результате?"
              maxLength={4000}
              {...form.register("description")}
            />
          </Field>
          <div className="two-columns">
            <Controller
              control={form.control}
              name="trainee"
              render={({ field, fieldState }) => (
                <Field
                  label="Стажёр *"
                  htmlFor="task-trainee"
                  error={fieldState.error?.message}
                >
                  <Select
                    id="task-trainee"
                    label="Стажёр"
                    name={field.name}
                    ref={field.ref}
                    onBlur={field.onBlur}
                    value={field.value}
                    onValueChange={field.onChange}
                    options={[
                      { value: "", label: "Выберите стажёра" },
                      ...(trainees.data ?? []).map((t) => ({
                        value: t.login,
                        label: t.name,
                      })),
                    ]}
                  />
                </Field>
              )}
            />
            <Controller
              control={form.control}
              name="template_id"
              render={({ field, fieldState }) => (
                <Field
                  label="Шаблон задания *"
                  htmlFor="task-template"
                  error={fieldState.error?.message}
                >
                  <Select
                    id="task-template"
                    label="Шаблон задания"
                    name={field.name}
                    ref={field.ref}
                    onBlur={field.onBlur}
                    value={field.value}
                    onValueChange={field.onChange}
                    options={[
                      { value: "", label: "Выберите шаблон" },
                      ...(templates.data ?? []).map((t) => ({
                        value: t.id,
                        label: t.name,
                      })),
                    ]}
                  />
                </Field>
              )}
            />
          </div>
          {!trainees.data?.length && (
            <div className="notice notice--amber">
              Сначала{" "}
              <Link href="/learning">создайте учётную запись стажёра</Link>.
            </div>
          )}
          <div className="row-between">
            <h2>Этапы и критерии</h2>
            <Button
              type="button"
              variant="secondary"
              onClick={() => setTemplateOpen(true)}
            >
              <Plus size={16} />
              Создать шаблон
            </Button>
          </div>
          {template ? (
            template.steps.map((step, i) => (
              <details className="template-step" key={i} open={i === 0}>
                <summary>
                  <span className="step-number">{i + 1}</span>
                  <strong>{step.title}</strong>
                  {step.require_file && (
                    <small className="muted">Нужен файл</small>
                  )}
                </summary>
                <p className="preserve-lines">{step.instructions}</p>
                <ul className="criteria-list">
                  {step.criteria.map((c, j) => (
                    <li key={j}>
                      <Check size={14} />
                      {c}
                    </li>
                  ))}
                </ul>
              </details>
            ))
          ) : (
            <EmptyState
              title="Выберите шаблон"
              description="Здесь появятся инструкции и критерии каждого этапа."
            />
          )}
          {create.isError && (
            <p className="field-error" role="alert">
              {errorMessage(create.error)}
            </p>
          )}
        </Card>
        <aside className="assignment-aside">
          <Card>
            <h2>План для стажёра</h2>
            <p className="muted">
              {template
                ? `${template.steps.length} последовательных этапов`
                : "План появится после выбора шаблона"}
            </p>
            <ol className="plan-list">
              {template?.steps.map((s, i) => (
                <li key={i}>
                  <span>{i + 1}</span>
                  {s.title}
                </li>
              ))}
            </ol>
          </Card>
          <Card className="assignment-note">
            <Sparkles size={22} />
            <h3>Помощь на каждом этапе</h3>
            <p>
              ИИ отвечает по материалам задания и предварительно проверяет
              результат.
            </p>
            <small>Окончательное решение принимает наставник.</small>
          </Card>
          <Button
            type="submit"
            busy={create.isPending}
            className="full-width"
            disabled={!trainees.data?.length}
          >
            Назначить задание
          </Button>
          <p className="muted small">
            После назначения можно добавить исходные документы во вкладке
            задания.
          </p>
        </aside>
      </form>
      <Modal
        open={templateOpen}
        onOpenChange={setTemplateOpen}
        title="Собственный шаблон"
        description="До 12 этапов. Инструкции и критерии будут скопированы в новое задание."
        wide
      >
        <div className="stack">
          <div className="two-columns">
            <Field label="Название *">
              <Input
                maxLength={140}
                value={templateName}
                onChange={(e) => setTemplateName(e.target.value)}
              />
            </Field>
            <Field label="Подразделение *">
              <Input
                maxLength={180}
                value={department}
                onChange={(e) => setDepartment(e.target.value)}
              />
            </Field>
          </div>
          {steps.map((s, i) => (
            <Card className="template-editor-step" key={i}>
              <div className="row-between">
                <h3>Этап {i + 1}</h3>
                <Button
                  variant="ghost"
                  className="icon-button"
                  disabled={steps.length === 1}
                  aria-label={`Удалить этап ${i + 1}`}
                  onClick={() => setSteps((a) => a.filter((_, n) => n !== i))}
                >
                  <Trash2 size={16} />
                </Button>
              </div>
              {(["title", "instructions", "criteria"] as const).map((field) => (
                <Field
                  key={field}
                  label={
                    field === "title"
                      ? "Название *"
                      : field === "instructions"
                        ? "Инструкция *"
                        : "Критерии * · по одному в строке"
                  }
                >
                  {field === "title" ? (
                    <Input
                      maxLength={140}
                      value={s[field]}
                      onChange={(e) =>
                        setSteps((a) =>
                          a.map((v, n) =>
                            n === i ? { ...v, [field]: e.target.value } : v,
                          ),
                        )
                      }
                    />
                  ) : (
                    <Textarea
                      maxLength={field === "instructions" ? 2500 : 4811}
                      value={s[field]}
                      onChange={(e) =>
                        setSteps((a) =>
                          a.map((v, n) =>
                            n === i ? { ...v, [field]: e.target.value } : v,
                          ),
                        )
                      }
                    />
                  )}
                </Field>
              ))}
              <label className="checkbox-row">
                <input
                  type="checkbox"
                  checked={s.require_file}
                  onChange={(e) =>
                    setSteps((a) =>
                      a.map((v, n) =>
                        n === i ? { ...v, require_file: e.target.checked } : v,
                      ),
                    )
                  }
                />
                Для результата обязателен файл
              </label>
            </Card>
          ))}
          <Button
            variant="secondary"
            disabled={steps.length >= 12}
            onClick={() => setSteps((a) => [...a, blankStep()])}
          >
            <Plus size={16} />
            Добавить этап
          </Button>
          {createTemplate.isError && (
            <p className="field-error" role="alert">
              {errorMessage(createTemplate.error)}
            </p>
          )}
        </div>
        <footer className="dialog-actions">
          <Button variant="secondary" onClick={() => setTemplateOpen(false)}>
            Отмена
          </Button>
          <Button
            busy={createTemplate.isPending}
            disabled={
              !templateName.trim() ||
              !department.trim() ||
              steps.some(
                (s) =>
                  !s.title.trim() ||
                  !s.instructions.trim() ||
                  !s.criteria.trim() ||
                  s.criteria.split("\n").filter((l) => l.trim()).length > 12 ||
                  s.criteria
                    .split("\n")
                    .some((l) => Array.from(l.trim()).length > 400),
              )
            }
            onClick={() => createTemplate.mutate()}
          >
            Сохранить шаблон
          </Button>
        </footer>
      </Modal>
    </>
  );
}
