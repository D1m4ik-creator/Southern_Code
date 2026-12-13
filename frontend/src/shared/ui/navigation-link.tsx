"use client";
import Link from "next/link";
import { useRouter } from "next/navigation";
import type { ComponentProps } from "react";
import { toast } from "sonner";
import { errorMessage } from "@/shared/api/client";
import {
  hasNavigationGuards,
  runNavigationGuards,
} from "@/shared/lib/navigation-guards";
export function NavigationLink({
  href,
  ...props
}: Omit<ComponentProps<typeof Link>, "href" | "onNavigate"> & {
  href: string;
}) {
  const router = useRouter();
  return (
    <Link
      {...props}
      href={href}
      onNavigate={(event) => {
        if (!hasNavigationGuards()) return;
        event.preventDefault();
        void runNavigationGuards()
          .then(() => router.push(href))
          .catch((error: unknown) =>
            toast.error(
              `${errorMessage(error)} Переход отменён, текст остался в форме.`,
            ),
          );
      }}
    />
  );
}
