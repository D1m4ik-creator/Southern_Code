"use client";
import { useQuery } from "@tanstack/react-query";
import { useSession } from "@/entities/user";
import { api } from "@/shared/api/client";
import type { Schema } from "@/shared/api/types";
import { formatDate } from "@/shared/lib/utils";
import { Badge, Card, EmptyState, ErrorState, Spinner } from "@/shared/ui";
export function AnalyticsView() {
  const { data: user } = useSession();
  const query = useQuery({
    queryKey: ["analytics"],
    queryFn: () => api<Schema<"WorkloadAnalytics">>("/analytics/workload"),
    enabled: user?.role === "mentor",
  });
  if (user?.role !== "mentor")
    return (
      <EmptyState
        title="Отчёт доступен наставнику"
        description="Ваши результаты доступны в разделе обучения."
      />
    );
  if (query.isPending) return <Spinner />;
  if (query.isError)
    return (
      <ErrorState error={query.error} retry={() => void query.refetch()} />
    );
  const d = query.data;
  return (
    <>
      <header className="page-header">
        <div>
          <h1>Нагрузка команды</h1>
          <p>Очередь проверки, возвраты и явно измеренное время.</p>
        </div>
        <Badge>На {formatDate(d.as_of, true)}</Badge>
      </header>
      <div className="analytics-metrics">
        {[
          ["В очереди", d.totals.queue],
          ["Проверок", d.totals.reviews],
          ["Возвратов", d.totals.returns],
          ["Минут проверки", d.totals.review_minutes],
        ].map(([label, value]) => (
          <Card className="metric-card" key={String(label)}>
            <span>{label}</span>
            <strong>{value}</strong>
          </Card>
        ))}
      </div>
      <Card>
        <h2>По стажёрам</h2>
        {!d.trainees.length ? (
          <EmptyState
            title="Данных пока нет"
            description="Отчёт появится по мере назначения и проверки заданий."
          />
        ) : (
          <div className="table-scroll">
            <table className="task-table">
              <thead>
                <tr>
                  <th>Стажёр</th>
                  <th>Активных заданий</th>
                  <th>На проверке</th>
                  <th>Возвратов</th>
                  <th>Минут проверки</th>
                  <th>Покрытие замерами</th>
                </tr>
              </thead>
              <tbody>
                {d.trainees.map((t) => (
                  <tr key={t.trainee.login}>
                    <td>
                      <strong>{t.trainee.name}</strong>
                    </td>
                    <td>{t.active_tasks}</td>
                    <td>{t.queue}</td>
                    <td>{t.returns}</td>
                    <td>{t.review_minutes}</td>
                    <td>{Math.round(t.timing_coverage * 100)}%</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
      <div className="notice">
        <p>{d.calculation}</p>
      </div>
    </>
  );
}
