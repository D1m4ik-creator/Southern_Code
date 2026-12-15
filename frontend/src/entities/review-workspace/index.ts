import { useQuery } from "@tanstack/react-query";
import { api } from "@/shared/api/client";
import type { Schema } from "@/shared/api/types";

export const stageURL = (task: string, stage: string) =>
  `/tasks/${encodeURIComponent(task)}/stages/${encodeURIComponent(stage)}`;
export const submissionURL = (
  task: string,
  stage: string,
  submission: string,
) => `${stageURL(task, stage)}/submissions/${encodeURIComponent(submission)}`;
export function useReviewTimer(
  task: string,
  stage: string,
  submission: string,
  enabled: boolean,
) {
  return useQuery({
    queryKey: ["review-workspace", task, stage, submission, "timer"],
    queryFn: () =>
      api<Schema<"ReviewTimerResponse">>(
        `${submissionURL(task, stage, submission)}/timer`,
      ),
    enabled: enabled && !!submission,
    refetchInterval: 10000,
  });
}
export function elapsedLabel(seconds: number) {
  const total = Math.max(0, Math.floor(seconds));
  return `${Math.floor(total / 3600)
    .toString()
    .padStart(2, "0")}:${Math.floor((total / 60) % 60)
    .toString()
    .padStart(2, "0")}:${(total % 60).toString().padStart(2, "0")}`;
}
export const queueLabels = {
  submitted: "Первая сдача",
  resubmitted: "Повторная сдача",
  changes_requested: "На доработке",
  help: "Нужна помощь",
};
export const verdictLabels = {
  confirm: "Верно",
  false_positive: "Ложное срабатывание",
  advice: "Рекомендация",
};
