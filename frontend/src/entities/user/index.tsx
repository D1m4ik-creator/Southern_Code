"use client";
import { useQuery } from "@tanstack/react-query";
import { api, ApiError } from "@/shared/api/client";
import type { User } from "@/shared/api/types";
export const sessionKey = ["session", "me"] as const;
export function useSession() {
  return useQuery({
    queryKey: sessionKey,
    queryFn: async () => {
      try {
        return await api<User>("/me");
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
