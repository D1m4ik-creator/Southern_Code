"use client";
import Link from "next/link";
import { useMemo, useState } from "react";
import {
  ArrowDownUp,
  ArrowRight,
  Check,
  FileText,
  Plus,
  Search,
} from "lucide-react";
import { useDashboard, statusLabels, statusTone } from "@/entities/task";
import { useSession } from "@/entities/user";
import {
  Badge,
  Card,
  EmptyState,
  ErrorState,
  Input,
  Skeleton,
} from "@/shared/ui";
import { formatDate } from "@/shared/lib/utils";
export function TasksView() {
  const { data: user } = useSession(),
    query = useDashboard();
  const [search, setSearch] = useState(""),
    [status, setStatus] = useState(""),
    [trainee, setTrainee] = useState(""),
    [oldest, setOldest] = useState(false);
  const mentor = user?.role === "mentor";
  const data = query.data;
  const list = useMemo(
    () =>
      (data?.tasks ?? [])
        .filter(
          (t) =>
            (!status || t.status === status) &&
            (!trainee || t.trainee.login === trainee) &&
            `${t.title} ${t.subject} ${t.trainee.name}`
              .toLocaleLowerCase()
              .includes(search.toLocaleLowerCase()),
        )
        .sort((a, b) =>
          oldest
            ? (a.awaiting_since ?? a.updated_at).localeCompare(
                b.awaiting_since ?? b.updated_at,
              )
            : b.updated_at.localeCompare(a.updated_at),
        ),
    [data, status, trainee, search, oldest],
  );
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );
  const current = data?.tasks.find(
    (t) => t.status === "working" || t.status === "changes_requested",
  );
  return (
    <>
      <header className="page-header">
        <div>
          <h1>{mentor ? "Задания команды" : "Мои задания"}</h1>
          <p>
            {mentor
              ? "Проверяйте результаты, поддерживайте стажёров и следите за прогрессом."
              : `${user?.name.split(" ")[0] ?? ""}, продолжите текущий этап или вернитесь к доработке.`}
          </p>
        </div>
        {mentor && (
          <Link className="button" href="/tasks/new">
            <Plus size={17} />
            Новое задание
          </Link>
        )}
      </header>
      {query.isPending ? (
        <div className="dashboard-grid">
          <Skeleton />
          <Skeleton />
          <Skeleton />
        </div>
      ) : (
        <div className="dashboard-grid">
          {!mentor && current ? (
            <Card className="continue-card">
              <div>
                <Badge tone="green">Текущее задание</Badge>
                <h2>{current.subject}</h2>
                <p>{current.title}</p>
                <small className="muted">{current.stage_title}</small>
                <Link className="button" href={`/tasks/${current.id}`}>
                  Продолжить
                  <ArrowRight size={16} />
                </Link>
              </div>
              <div
                className="progress-ring"
                style={
                  {
                    "--progress": `${current.total ? (current.accepted / current.total) * 100 : 0}%`,
                  } as React.CSSProperties
                }
              >
                <span>
                  <strong>
                    {current.accepted} / {current.total}
                  </strong>
                  <small>принято</small>
                </span>
              </div>
            </Card>
          ) : (
            <Card className="metric-card">
              <span>{mentor ? "Ожидают проверки" : "Активных заданий"}</span>
              <strong>
                {mentor
                  ? (data?.awaiting_review ?? 0)
                  : (data?.tasks.filter((t) => t.status !== "completed")
                      .length ?? 0)}
              </strong>
              <small className="muted">
                {mentor
                  ? "Результаты готовы к вашему решению"
                  : "Прогресс сохраняется по каждому этапу"}
              </small>
            </Card>
          )}
          <Card className="metric-card">
            <span>Нужна {mentor ? "помощь" : "доработка"}</span>
            <strong>
              {mentor ? (data?.need_help ?? 0) : (data?.reworking ?? 0)}
            </strong>
            <small className="muted">
              {mentor
                ? "Стажёры оставили запрос помощи"
                : data?.reworking
                  ? "Есть комментарии наставника"
                  : "Новых замечаний нет"}
            </small>
          </Card>
          <Card className="metric-card">
            <span>{mentor ? "Завершено" : "На проверке"}</span>
            <strong>
              {mentor ? (data?.completed ?? 0) : (data?.awaiting_review ?? 0)}
            </strong>
            <small className="muted">
              {mentor
                ? "Все этапы приняты"
                : data?.awaiting_review
                  ? "Ожидают решения наставника"
                  : "Нет отправок на проверке"}
            </small>
          </Card>
        </div>
      )}
      <Card className="task-list-card">
        <div className="section-heading">
          <h2>
            {mentor ? "Задания и результаты" : "Все задания"}
            <span className="count">{list.length}</span>
          </h2>
          <button
            className="text-button muted"
            onClick={() => setOldest((s) => !s)}
          >
            <ArrowDownUp size={15} />
            {oldest ? "Сначала ранние" : "Сначала обновлённые"}
          </button>
        </div>
        <div className="list-toolbar">
          <div className="search-input">
            <Search size={17} />
            <Input
              aria-label="Поиск заданий"
              placeholder="Найти задание или деталь"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
          </div>
          <select
            className="input filter-select"
            aria-label="Статус задания"
            value={status}
            onChange={(e) => setStatus(e.target.value)}
          >
            <option value="">Все статусы</option>
            {["working", "in_review", "changes_requested", "completed"].map(
              (s) => (
                <option key={s} value={s}>
                  {statusLabels[s]}
                </option>
              ),
            )}
          </select>
          {mentor && (
            <select
              className="input filter-select"
              aria-label="Стажёр"
              value={trainee}
              onChange={(e) => setTrainee(e.target.value)}
            >
              <option value="">Все стажёры</option>
              {data?.trainees?.map((t) => (
                <option key={t.login} value={t.login}>
                  {t.name}
                </option>
              ))}
            </select>
          )}
        </div>
        {query.isPending ? (
          <div className="stack">
            <Skeleton />
            <Skeleton />
            <Skeleton />
          </div>
        ) : list.length === 0 ? (
          <EmptyState
            title={
              search || status || trainee
                ? "Ничего не найдено"
                : "Заданий пока нет"
            }
            description={
              mentor
                ? "Назначьте первое задание или измените условия поиска."
                : "Здесь появятся задания от наставника. Попробуйте изменить фильтры."
            }
            action={
              mentor && !data?.tasks.length ? (
                <Link className="button" href="/tasks/new">
                  Назначить задание
                </Link>
              ) : undefined
            }
          />
        ) : (
          <div className="table-scroll">
            <table className="task-table">
              <thead>
                <tr>
                  <th>Задание</th>
                  {mentor && <th>Стажёр</th>}
                  <th>Принято этапов</th>
                  <th>Статус</th>
                  <th>Обновлено</th>
                  <th>
                    <span className="sr-only">Открыть</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {list.map((task) => (
                  <tr key={task.id}>
                    <td>
                      <Link
                        href={`/tasks/${task.id}`}
                        className="task-title-link"
                      >
                        <span className="file-icon">
                          <FileText size={17} />
                        </span>
                        <span>
                          <strong>{task.subject}</strong>
                          <small>{task.title}</small>
                          {task.help && (
                            <small className="warning-text">
                              Запрос помощи: {task.help}
                            </small>
                          )}
                        </span>
                      </Link>
                    </td>
                    {mentor && <td>{task.trainee.name}</td>}
                    <td>
                      <span className="inline-progress">
                        <span>
                          <i
                            style={{
                              width: `${task.total ? (task.accepted / task.total) * 100 : 0}%`,
                            }}
                          />
                        </span>
                        {task.accepted} из {task.total}
                      </span>
                    </td>
                    <td>
                      <Badge tone={statusTone(task.status)}>
                        {statusLabels[task.status]}
                      </Badge>
                      {task.pending_findings > 0 && (
                        <small className="table-note">
                          Замечаний: {task.pending_findings}
                        </small>
                      )}
                    </td>
                    <td className="muted nowrap">
                      {formatDate(task.updated_at)}
                    </td>
                    <td>
                      <Link
                        className="icon-link"
                        href={`/tasks/${task.id}`}
                        aria-label={`Открыть ${task.title}`}
                      >
                        <ArrowRight size={18} />
                      </Link>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
      <div className="dashboard-footer">
        <Check size={16} />
        <span>
          Отправленная версия сохраняется в истории. Итоговое решение по этапу
          принимает наставник.
        </span>
      </div>
    </>
  );
}
