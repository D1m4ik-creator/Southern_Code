import { TaskDetailsView } from "@/views/task-details";
export default async function Page({
  params,
  searchParams,
}: {
  params: Promise<{ id: string }>;
  searchParams: Promise<{ stage?: string; submission?: string }>;
}) {
  const { id } = await params;
  const { stage, submission } = await searchParams;
  return (
    <TaskDetailsView
      key={`${id}:${stage ?? ""}:${submission ?? ""}`}
      id={id}
      initialStage={stage}
      initialSubmission={submission}
    />
  );
}
