"use client";
import { Select } from "@/shared/ui/select";
import Link from "next/link";
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowDown, ArrowUp, GraduationCap, Plus } from "lucide-react";
import { useSession } from "@/entities/user";
import { api, ApiError, errorMessage, json } from "@/shared/api/client";
import type { Schema } from "@/shared/api/types";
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
function LearningProfile({
  login,
  mentor,
}: {
  login: string;
  mentor: boolean;
}) {
  const client = useQueryClient();
  const query = useQuery({
    queryKey: ["learning", login],
    queryFn: () =>
      api<Schema<"LearningProfile">>(`/trainees/${login}/learning`),
  });
  const [edit, setEdit] = useState(false),
    [goal, setGoal] = useState(""),
    [ordered, setOrdered] = useState<string[]>([]);
  const save = useMutation({
    mutationFn: () =>
      api<Schema<"LearningPath">>(
        `/trainees/${login}/plan`,
        json("PUT", {
          version: query.data!.path.plan.version,
          goal: goal.trim(),
          task_ids: ordered,
        } satisfies Schema<"PlanInput">),
      ),
    onError: async (error) => {
      if (error instanceof ApiError && error.status === 409)
        await client.invalidateQueries({ queryKey: ["learning", login] });
    },
    onSuccess: () => {
      setEdit(false);
      void client.invalidateQueries({ queryKey: ["learning", login] });
    },
  });
  if (query.isPending) return <Spinner label="Загружаем профиль обучения…" />;
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );
  const data = query.data;
  return (
    <>
      <Card>
        <div className="section-heading">
          <h2>План обучения · {data.trainee.name}</h2>
          {mentor && (
            <Button
              variant="secondary"
              onClick={() => {
                setGoal(data.path.plan.goal);
                setOrdered(data.path.tasks.map((t) => t.id));
                setEdit(true);
              }}
            >
              Изменить план
            </Button>
          )}
        </div>
        <p>{data.path.plan.goal || "Цель обучения пока не задана."}</p>
        <div className="learning-task-list">
          {data.path.tasks.map((t, i) => (
            <Link key={t.id} href={`/tasks/${t.id}`}>
              <span className="step-number">{i + 1}</span>
              <span>
                <strong>{t.title}</strong>
                <small>
                  {t.accepted} из {t.total} этапов принято
                </small>
              </span>
              {t.id === data.path.next_task_id && (
                <Badge tone="green">Следующий шаг</Badge>
              )}
            </Link>
          ))}
        </div>
        {!data.path.tasks.length && (
          <EmptyState
            title="План ещё не заполнен"
            description="Назначенные задания появятся здесь автоматически."
          />
        )}
      </Card>
      <div className="two-columns">
        <Card>
          <h2>Подтверждённые результаты</h2>
          {data.competencies.length ? (
            data.competencies.map((c) => (
              <div className="competency" key={c.key}>
                <h3>{c.title}</h3>
                <p>{c.subject}</p>
                <Badge tone="green">
                  Принято: {c.accepted} / {c.assigned}
                </Badge>
                <small className="muted">
                  С первого раза: {c.accepted_first_try} · возвратов:{" "}
                  {c.returns}
                </small>
                {c.evidence.slice(0, 3).map((e) => (
                  <Link
                    key={e.submission_id}
                    href={`/tasks/${e.task_id}`}
                    className="text-link"
                  >
                    Открыть подтверждённую работу
                  </Link>
                ))}
              </div>
            ))
          ) : (
            <p className="muted">
              Результаты появятся после принятия этапов наставником.
            </p>
          )}
        </Card>
        <Card>
          <h2>Рекомендации</h2>
          {data.recommendations.length ? (
            data.recommendations.map((r, i) => (
              <article className="recommendation" key={i}>
                <h3>{r.title}</h3>
                <p>{r.reason}</p>
                {r.task_ids.slice(0, 2).map((id) => (
                  <Link key={id} href={`/tasks/${id}`} className="text-link">
                    Перейти к заданию
                  </Link>
                ))}
              </article>
            ))
          ) : (
            <p className="muted">
              Рекомендаций пока нет. Продолжайте работу над заданиями.
            </p>
          )}
        </Card>
      </div>
      <details className="calculation-note">
        <summary>Как рассчитывается профиль</summary>
        <p>{data.calculation}</p>
      </details>
      <Modal open={edit} onOpenChange={setEdit} title="План обучения">
        <Field label="Цель *">
          <Textarea
            value={goal}
            onChange={(e) => setGoal(e.target.value)}
            maxLength={1000}
          />
        </Field>
        <div className="plan-order">
          {ordered.map((id, i) => (
            <div className="row-between" key={id}>
              <span>
                {query.data.path.tasks.find((t) => t.id === id)?.title}
              </span>
              <div>
                <Button
                  variant="ghost"
                  className="icon-button"
                  disabled={i === 0}
                  aria-label="Поднять задание"
                  onClick={() =>
                    setOrdered((a) => {
                      const next = [...a];
                      [next[i - 1], next[i]] = [next[i], next[i - 1]];
                      return next;
                    })
                  }
                >
                  <ArrowUp size={16} />
                </Button>
                <Button
                  variant="ghost"
                  className="icon-button"
                  disabled={i === ordered.length - 1}
                  aria-label="Опустить задание"
                  onClick={() =>
                    setOrdered((a) => {
                      const next = [...a];
                      [next[i + 1], next[i]] = [next[i], next[i + 1]];
                      return next;
                    })
                  }
                >
                  <ArrowDown size={16} />
                </Button>
              </div>
            </div>
          ))}
        </div>
        {save.isError && (
          <p className="field-error">{errorMessage(save.error)}</p>
        )}
        <footer className="dialog-actions">
          <Button
            busy={save.isPending}
            disabled={!goal.trim()}
            onClick={() => save.mutate()}
          >
            Сохранить план
          </Button>
        </footer>
      </Modal>
    </>
  );
}
export function LearningView() {
  const { data: user } = useSession(),
    client = useQueryClient();
  const mentor = user?.role === "mentor";
  const trainees = useQuery({
    queryKey: ["trainees"],
    queryFn: () => api<Schema<"Users">>("/trainees"),
    enabled: mentor,
  });
  const [selected, setSelected] = useState(""),
    [open, setOpen] = useState(false),
    [name, setName] = useState(""),
    [login, setLogin] = useState(""),
    [password, setPassword] = useState("");
  const create = useMutation({
    mutationFn: () =>
      api<Schema<"User">>(
        "/trainees",
        json("POST", {
          name: name.trim(),
          login,
          password,
        } satisfies Schema<"TraineeInput">),
      ),
    onSuccess: (t) => {
      void client.invalidateQueries({ queryKey: ["trainees"] });
      setSelected(t.login);
      setOpen(false);
      setPassword("");
      setName("");
      setLogin("");
    },
  });
  const active = mentor ? selected || trainees.data?.[0]?.login : user?.login;
  return (
    <>
      <header className="page-header">
        <div>
          <h1>{mentor ? "Стажёры и обучение" : "Моё обучение"}</h1>
          <p>
            Последовательность заданий, подтверждённые результаты и
            рекомендации.
          </p>
        </div>
        {mentor && (
          <Button onClick={() => setOpen(true)}>
            <Plus size={16} />
            Добавить стажёра
          </Button>
        )}
      </header>
      {mentor && (
        <div className="trainee-selector">
          <GraduationCap size={20} />
          <Select
            label="Профиль стажёра"
            value={active ?? ""}
            onValueChange={setSelected}
            options={
              trainees.data?.length
                ? trainees.data.map((t) => ({ value: t.login, label: t.name }))
                : [{ value: "", label: "Стажёров пока нет" }]
            }
            disabled={!trainees.data?.length}
          />
        </div>
      )}
      {trainees.isError ? (
        <ErrorState
          error={trainees.error}
          retry={() => void trainees.refetch()}
        />
      ) : active ? (
        <LearningProfile key={active} login={active} mentor={mentor} />
      ) : (
        <Card>
          <EmptyState
            title="Стажёров пока нет"
            description="Создайте первую учётную запись, затем назначьте задание."
          />
        </Card>
      )}
      <Modal
        open={open}
        onOpenChange={(o) => {
          setOpen(o);
          if (!o) setPassword("");
        }}
        title="Учётная запись стажёра"
      >
        <form
          className="stack"
          onSubmit={(e) => {
            e.preventDefault();
            create.mutate();
          }}
        >
          <Field label="Имя *">
            <Input
              value={name}
              onChange={(e) => setName(e.target.value)}
              maxLength={100}
              autoComplete="off"
            />
          </Field>
          <Field
            label="Логин *"
            hint="3–40 символов: латинские буквы, цифры, точка, дефис или подчёркивание."
          >
            <Input
              value={login}
              onChange={(e) => setLogin(e.target.value)}
              maxLength={40}
              autoCapitalize="none"
              autoComplete="off"
            />
          </Field>
          <Field
            label="Пароль *"
            hint="От 12 до 72 байт UTF-8. Передайте стажёру безопасным способом."
          >
            <Input
              type="password"
              autoComplete="new-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </Field>
          {create.isError && (
            <p className="field-error">{errorMessage(create.error)}</p>
          )}
          <Button
            type="submit"
            busy={create.isPending}
            disabled={
              !name.trim() ||
              !/^[a-z][a-z0-9._-]{2,39}$/.test(login) ||
              new TextEncoder().encode(password).length < 12 ||
              new TextEncoder().encode(password).length > 72
            }
          >
            Создать стажёра
          </Button>
        </form>
      </Modal>
    </>
  );
}
