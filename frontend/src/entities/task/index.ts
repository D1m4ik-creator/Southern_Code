import { useQuery } from "@tanstack/react-query";
import { api } from "@/shared/api/client";
import type { Task, Stage, Progress, Schema } from "@/shared/api/types";
import { taskKey } from "./keys";
export { taskKey } from "./keys";
export { useTaskActions } from "./actions";
export function useTask(id: string, watch = false) {
  return useQuery({
    queryKey: taskKey(id),
    queryFn: ({ signal }) =>
      api<Task>(`/tasks/${encodeURIComponent(id)}`, { signal }),
    structuralSharing: (old, incoming) =>
      old && (old as Task).version > (incoming as Task).version
        ? old
        : incoming,
    refetchOnWindowFocus: false,
    refetchInterval: (query) =>
      watch ||
      query.state.data?.stages.some((stage) => stage.status === "in_review")
        ? 5000
        : false,
    refetchIntervalInBackground: false,
  });
}
export function useDashboard() {
  return useQuery({
    queryKey: ["dashboard"],
    queryFn: () => api<Schema<"Dashboard">>("/dashboard"),
    refetchInterval: 15000,
    refetchIntervalInBackground: false,
  });
}
export function editable(stage: Stage) {
  return stage.status === "working" || stage.status === "changes_requested";
}
export function currentStage(task: Task) {
  return (
    task.stages.find((s) => s.status !== "accepted" && s.status !== "locked") ??
    task.stages.at(-1)
  );
}
export function taskStatus(task: Task): Schema<"TaskStatus"> {
  if (task.completed_at) return "completed";
  const status = currentStage(task)?.status;
  return status === "in_review" || status === "changes_requested"
    ? status
    : "working";
}
export const statusLabels: Record<string, string> = {
  locked: "Впереди",
  working: "В работе",
  in_review: "На проверке",
  changes_requested: "Доработка",
  accepted: "Принято",
  completed: "Завершено",
};
export const statusTone = (status: string) =>
  status === "changes_requested"
    ? ("amber" as const)
    : status === "accepted" || status === "completed"
      ? ("green" as const)
      : ("neutral" as const);
export type { Task, Stage, Progress };
