import { TaskDetailsView } from "@/views/task-details";
export default async function Page({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <TaskDetailsView id={id} />;
}
