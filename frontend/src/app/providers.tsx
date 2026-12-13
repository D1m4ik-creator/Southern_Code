"use client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ThemeProvider } from "next-themes";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { Toaster } from "sonner";
import { sessionKey } from "@/entities/user";
import StatusMark from "@/shared/ui/react-bits/StatusMark";

function SessionEvents({ client }: { client: QueryClient }) {
  const router = useRouter();
  useEffect(() => {
    const expired = () => {
      // Keep the active session query attached to its observers so AppShell
      // receives the signed-out state and redirects to the login page.
      client.setQueryData(sessionKey, null);
      client.removeQueries({
        predicate: (query) => query.queryKey[0] !== sessionKey[0],
      });
    };
    const channel =
      typeof BroadcastChannel !== "undefined"
        ? new BroadcastChannel("southern-code:session")
        : null;
    if (channel)
      channel.onmessage = () => {
        client.clear();
        router.replace("/tasks");
        router.refresh();
        void client.refetchQueries({ queryKey: sessionKey });
      };
    window.addEventListener("southern-code:session-expired", expired);
    return () => {
      window.removeEventListener("southern-code:session-expired", expired);
      channel?.close();
    };
  }, [client, router]);
  return null;
}
export function Providers({ children }: { children: React.ReactNode }) {
  const [client] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: { staleTime: 15_000, retry: false },
          mutations: { retry: false },
        },
      }),
  );
  return (
    <ThemeProvider attribute="class" defaultTheme="system" enableSystem>
      <QueryClientProvider client={client}>
        <SessionEvents client={client} />
        {children}
        <Toaster
          closeButton
          position="bottom-right"
          icons={{
            success: <StatusMark status="done" size={21} />,
            error: <StatusMark status="failed" size={21} />,
            loading: <StatusMark status="running" size={21} />,
          }}
          toastOptions={{
            className: "app-toast",
            style: {
              background: "var(--surface)",
              color: "var(--foreground)",
              border: "1px solid var(--border)",
              borderRadius: "16px",
            },
          }}
        />
      </QueryClientProvider>
    </ThemeProvider>
  );
}
