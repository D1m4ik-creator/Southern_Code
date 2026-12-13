"use client";
import { NavigationLink as Link } from "@/shared/ui/navigation-link";
import { runNavigationGuards } from "@/shared/lib/navigation-guards";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { useTheme } from "next-themes";
import { useQueryClient } from "@tanstack/react-query";
import {
  BookOpen,
  Boxes,
  ChartNoAxesCombined,
  ChevronRight,
  GraduationCap,
  LayoutDashboard,
  LogOut,
  Menu,
  MessageSquare,
  Moon,
  Settings,
  Sun,
  Users,
} from "lucide-react";
import { useSession, sessionKey } from "@/entities/user";
import {
  api,
  broadcastSessionChange,
  errorMessage,
  json,
} from "@/shared/api/client";
import { initials, cn } from "@/shared/lib/utils";
import { Button, ErrorState, Modal, Spinner } from "@/shared/ui";
import { toast } from "sonner";

export function AppShell({ children }: { children: React.ReactNode }) {
  const session = useSession();
  const router = useRouter();
  const pathname = usePathname();
  const { resolvedTheme, setTheme } = useTheme();
  const client = useQueryClient();
  const [mobile, setMobile] = useState(false);
  const [logoutBusy, setLogoutBusy] = useState(false);
  useEffect(() => {
    if (session.data === null)
      router.replace(`/login?next=${encodeURIComponent(pathname)}`);
  }, [session.data, pathname, router]);
  async function logout() {
    setLogoutBusy(true);
    try {
      await runNavigationGuards();
      await api("/auth/logout", json("POST"));
      client.clear();
      client.setQueryData(sessionKey, null);
      broadcastSessionChange();
      router.replace("/login");
    } catch (error) {
      toast.error(errorMessage(error));
    } finally {
      setLogoutBusy(false);
    }
  }
  if (session.isPending || session.data === null)
    return <Spinner label="Открываем рабочее пространство…" />;
  if (session.isError)
    return (
      <main className="standalone-state">
        <ErrorState
          error={session.error}
          retry={() => void session.refetch()}
        />
      </main>
    );
  const user = session.data;
  if (!user) return null;
  const mentor = user.role === "mentor";
  const links = [
    {
      href: "/tasks",
      title: mentor ? "Задания команды" : "Мои задания",
      icon: LayoutDashboard,
    },
    { href: "/library", title: "Документы завода", icon: Boxes },
    { href: "/knowledge", title: "База знаний", icon: BookOpen },
    { href: "/messages", title: "Сообщения", icon: MessageSquare },
    {
      href: "/learning",
      title: mentor ? "Стажёры и обучение" : "Моё обучение",
      icon: mentor ? Users : GraduationCap,
    },
    ...(mentor
      ? [
          {
            href: "/analytics",
            title: "Нагрузка команды",
            icon: ChartNoAxesCombined,
          },
        ]
      : []),
    { href: "/settings", title: "Настройки", icon: Settings },
  ];
  const navigation = (
    <>
      <Link href="/tasks" className="brand" onClick={() => setMobile(false)}>
        <span className="brand-mark">Т</span>
        <span>
          <strong>Техно</strong>
          <small>Гидропривод</small>
        </span>
      </Link>
      <nav className="sidebar-nav" aria-label="Основная навигация">
        {links.map(({ href, title, icon: Icon }) => (
          <Link
            key={href}
            href={href}
            onClick={() => setMobile(false)}
            className={cn(
              "nav-link",
              pathname.startsWith(href) && "nav-link--active",
            )}
            aria-current={pathname.startsWith(href) ? "page" : undefined}
          >
            <Icon size={18} />
            <span>{title}</span>
          </Link>
        ))}
      </nav>
      <div className="sidebar-bottom">
        <div className="sidebar-note">
          <span className="status-dot" />
          <strong>
            {mentor ? "Решения сохраняются" : "Работа сохраняется"}
          </strong>
          <p>
            {mentor
              ? "История проверки остаётся с каждой отправленной версией."
              : "Черновик — автоматически. Отправленная версия — в истории этапа."}
          </p>
        </div>
        <Button
          variant="ghost"
          className="theme-toggle"
          onClick={() => setTheme(resolvedTheme === "dark" ? "light" : "dark")}
        >
          {resolvedTheme === "dark" ? <Moon size={16} /> : <Sun size={16} />}
          <span>Сменить тему</span>
        </Button>
        <Link href="/settings" className="profile">
          <span className="avatar">{initials(user.name)}</span>
          <span>
            <strong>{user.name}</strong>
            <small>{mentor ? "Наставник" : "Стажёр"}</small>
          </span>
          <ChevronRight size={15} />
        </Link>
        <Button
          variant="ghost"
          onClick={logout}
          busy={logoutBusy}
          className="logout-button"
        >
          <LogOut size={15} />
          Выйти
        </Button>
      </div>
    </>
  );
  return (
    <div className="app-shell">
      <a href="#main" className="skip-link">
        Перейти к содержимому
      </a>
      <aside className="sidebar">{navigation}</aside>
      <header className="mobile-topbar">
        <Button
          variant="ghost"
          className="icon-button"
          aria-label="Открыть меню"
          onClick={() => setMobile(true)}
        >
          <Menu size={21} />
        </Button>
        <span className="mobile-brand">Техно</span>
        <span className="avatar avatar--small">{initials(user.name)}</span>
      </header>
      <Modal open={mobile} onOpenChange={setMobile} title="Навигация">
        <div className="mobile-navigation">{navigation}</div>
      </Modal>
      <main id="main" className="app-main">
        <div className="workspace-label">
          Рабочее пространство <span>/</span> {mentor ? "Наставник" : "Стажёр"}
        </div>
        {children}
      </main>
    </div>
  );
}
