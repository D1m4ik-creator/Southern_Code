"use client";
import { useQuery } from "@tanstack/react-query";
import { api, ApiError } from "@/shared/api/client";
import type { User } from "@/shared/api/types";
export const sessionKey = ["session", "me"] as const;
export const roleLabels: Record<User["role"], string> = {
  admin: "Администратор",
  mentor: "Наставник",
  trainee: "Стажёр",
};
export function workspaceDestination(user: User, next = "/tasks") {
  if (user.role === "admin") return next === "/settings" ? next : "/admin";
  return next === "/admin" || next.startsWith("/admin/") ? "/tasks" : next;
}
export function useSession() {
  return useQuery({
    queryKey: sessionKey,
    queryFn: async ({ signal }) => {
      try {
        return await api<User>("/me", { signal });
      } catch (error) {
        if (error instanceof ApiError && error.status === 401) return null;
        throw error;
      }
    },
    staleTime: 60_000,
    retry: false,
  });
}
export type { User } from "@/shared/api/types";
