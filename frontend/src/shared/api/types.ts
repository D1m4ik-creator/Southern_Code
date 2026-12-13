import type { components } from "./schema";
export type Schema<K extends keyof components["schemas"]> =
  components["schemas"][K];
export type User = Schema<"User">;
export type Task = Schema<"Task">;
export type Stage = Schema<"Stage">;
export type Progress = Schema<"Progress">;
export type Document = Schema<"Document">;
export type Finding = Schema<"Finding">;
export type Submission = Schema<"Submission">;
