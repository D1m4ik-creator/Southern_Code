"use client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ThemeProvider } from "next-themes";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { Toaster } from "sonner";
import { sessionKey } from "@/entities/user";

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
    <ThemeProvider
      attribute="class"
      defaultTheme="system"
      enableSystem
      disableTransitionOnChange
    >
      <QueryClientProvider client={client}>
        <SessionEvents client={client} />
        {children}
        <Toaster richColors closeButton position="bottom-right" />
      </QueryClientProvider>
    </ThemeProvider>
  );
}
