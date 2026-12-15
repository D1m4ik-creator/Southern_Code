"use client";
import { NavigationLink as Link } from "@/shared/ui/navigation-link";
import { runNavigationGuards } from "@/shared/lib/navigation-guards";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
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
  Settings,
  Sparkles,
  Users,
} from "lucide-react";
import { useSession, sessionKey, roleLabels } from "@/entities/user";
import {
  api,
  broadcastSessionChange,
  errorMessage,
  json,
} from "@/shared/api/client";
import { initials, cn } from "@/shared/lib/utils";
import { Button, ErrorState, Modal, Spinner } from "@/shared/ui";
import { toast } from "sonner";
import { Brand } from "@/shared/ui/brand";
import { Notifications } from "@/features/notifications";
import { ClipboardCheck } from "lucide-react";
import { ThemeToggle } from "@/shared/ui/theme-toggle";

export function AppShell({ children }: { children: React.ReactNode }) {
  const session = useSession();
  const router = useRouter();
  const pathname = usePathname();
  const client = useQueryClient();
  const [mobile, setMobile] = useState(false);
  const [logoutBusy, setLogoutBusy] = useState(false);
  const isAdmin = session.data?.role === "admin";
  const adminPage = pathname === "/admin" || pathname.startsWith("/admin/");
  const wrongWorkspace =
    !!session.data &&
    (isAdmin ? !adminPage && pathname !== "/settings" : adminPage);
  useEffect(() => {
    if (session.data === null)
      router.replace(`/login?next=${encodeURIComponent(pathname)}`);
  }, [session.data, pathname, router]);
  useEffect(() => {
    if (wrongWorkspace) router.replace(isAdmin ? "/admin" : "/tasks");
  }, [wrongWorkspace, isAdmin, router]);
  useEffect(() => {
    const desktop = window.matchMedia("(min-width: 801px)");
    const closeOnDesktop = () => {
      if (desktop.matches) setMobile(false);
    };
    desktop.addEventListener("change", closeOnDesktop);
    return () => desktop.removeEventListener("change", closeOnDesktop);
  }, []);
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
  if (session.isPending || session.data === null || wrongWorkspace)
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
  const links = isAdmin
    ? [
        { href: "/admin", title: "Пользователи", icon: Users },
        { href: "/settings", title: "Настройки", icon: Settings },
      ]
    : [
        {
          href: "/tasks",
          title: mentor ? "Задания команды" : "Мои задания",
          icon: LayoutDashboard,
        },
        ...(mentor
          ? [
              {
                href: "/review-queue",
                title: "Очередь проверок",
                icon: ClipboardCheck,
              },
            ]
          : []),
        { href: "/library", title: "Документы завода", icon: Boxes },
        { href: "/knowledge", title: "База знаний", icon: BookOpen },
        { href: "/messages", title: "Сообщения", icon: MessageSquare },
        { href: "/assistant", title: "ИИ-помощник", icon: Sparkles },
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
      <Link
        href={isAdmin ? "/admin" : "/tasks"}
        className="brand"
        onClick={() => setMobile(false)}
      >
        <Brand />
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
            {isAdmin
              ? "Управление доступом"
              : mentor
                ? "Решения сохраняются"
                : "Работа сохраняется"}
          </strong>
          <p>
            {isAdmin
              ? "Создавайте учётные записи и назначайте наставников."
              : mentor
                ? "История проверки остаётся с каждой отправленной версией."
                : "Черновик — автоматически. Отправленная версия — в истории этапа."}
          </p>
        </div>
        <ThemeToggle />
        <Link
          href="/settings"
          className="profile"
          onClick={() => setMobile(false)}
        >
          <span className="avatar">{initials(user.name)}</span>
          <span>
            <strong>{user.name}</strong>
            <small>{roleLabels[user.role]}</small>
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
          aria-expanded={mobile}
          aria-haspopup="dialog"
          onClick={() => setMobile(true)}
        >
          <Menu size={21} />
        </Button>
        <span className="mobile-brand">FOOLSTACK</span>
        <span className="avatar avatar--small">{initials(user.name)}</span>
      </header>
      <Modal open={mobile} onOpenChange={setMobile} title="Навигация" drawer>
        <div className="mobile-navigation">{navigation}</div>
      </Modal>
      <main id="main" className="app-main">
        <div className="workspace-topbar">
          <div className="workspace-label">
            Рабочее пространство <span>/</span> {roleLabels[user.role]}
          </div>
          {!isAdmin && <Notifications />}
        </div>
        {children}
      </main>
    </div>
  );
}
