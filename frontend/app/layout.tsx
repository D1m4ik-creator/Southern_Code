import type { Metadata } from "next";
import { Providers } from "@/app/providers";
import "@/app/styles/globals.css";
import "@/app/styles/polish.css";

export const metadata: Metadata = {
  title: {
    default: "Southern Code — Гидропривод",
    template: "%s · Southern Code",
  },
  description:
    "Рабочее пространство стажёра и наставника. От чертежа к самостоятельному решению.",
  robots: { index: false, follow: false },
};
export default function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="ru" suppressHydrationWarning>
      <body>
        <Providers>{children}</Providers>
      </body>
    </html>
  );
}
