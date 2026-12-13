"use client";
import { useState } from "react";
import { useTheme } from "next-themes";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Laptop, LogOut, Monitor, Moon, ShieldCheck, Sun } from "lucide-react";
import { toast } from "sonner";
import { useSession, sessionKey, roleLabels } from "@/entities/user";
import {
  api,
  broadcastSessionChange,
  errorMessage,
  json,
} from "@/shared/api/client";
import type { Schema } from "@/shared/api/types";
import { formatDate, initials } from "@/shared/lib/utils";
import { Badge, Button, Card, ErrorState, Modal, Spinner } from "@/shared/ui";
import { revealTheme } from "@/shared/lib/reveal-theme";
export function SettingsView() {
  const { data: user } = useSession(),
    { theme, setTheme } = useTheme(),
    client = useQueryClient();
  const sessions = useQuery({
    queryKey: ["device-sessions"],
    queryFn: () => api<Schema<"UserSession">[]>("/auth/sessions"),
  });
  const [target, setTarget] = useState<{ id?: string; all?: boolean } | null>(
      null,
    ),
    [busy, setBusy] = useState(false);
  async function revoke() {
    setBusy(true);
    try {
      await api(
        target?.all ? "/auth/logout-all" : `/auth/sessions/${target?.id}`,
        json(target?.all ? "POST" : "DELETE"),
      );
      const own =
        target?.all || sessions.data?.find((s) => s.id === target?.id)?.current;
      if (own) {
        client.clear();
        client.setQueryData(sessionKey, null);
        broadcastSessionChange();
      } else await client.invalidateQueries({ queryKey: ["device-sessions"] });
      setTarget(null);
      toast.success("Сеанс завершён");
    } catch (error) {
      toast.error(errorMessage(error));
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <header className="page-header">
        <div>
          <h1>Настройки</h1>
          <p>Профиль, оформление и устройства с доступом к платформе.</p>
        </div>
      </header>
      <div className="settings-grid">
        <Card>
          <h2>Профиль</h2>
          <div className="settings-profile">
            <span className="avatar avatar--large">
              {initials(user?.name ?? "")}
            </span>
            <div>
              <h3>{user?.name}</h3>
              <p className="muted">{user?.login}</p>
              <Badge>{user ? roleLabels[user.role] : ""}</Badge>
            </div>
          </div>
        </Card>
        <Card>
          <h2>Оформление</h2>
          <p className="muted">Выберите удобную тему рабочего пространства.</p>
          <div className="theme-options">
            {[
              { value: "light", title: "Светлая", icon: Sun },
              { value: "dark", title: "Тёмная", icon: Moon },
              { value: "system", title: "Системная", icon: Monitor },
            ].map(({ value, title, icon: Icon }) => (
              <button
                key={value}
                aria-pressed={theme === value}
                onClick={(event) => {
                  if (theme !== value)
                    void revealTheme(setTheme, value, event.currentTarget);
                }}
              >
                <Icon size={20} />
                {title}
              </button>
            ))}
          </div>
        </Card>
        <Card className="sessions-card">
          <div className="section-heading">
            <h2>
              <ShieldCheck size={20} />
              Устройства и сеансы
            </h2>
            <Button
              variant="secondary"
              onClick={() => setTarget({ all: true })}
            >
              Выйти на всех устройствах
            </Button>
          </div>
          {sessions.isPending ? (
            <Spinner />
          ) : sessions.isError ? (
            <ErrorState
              error={sessions.error}
              retry={() => void sessions.refetch()}
            />
          ) : (
            sessions.data.map((s) => (
              <div className="device-session" key={s.id}>
                <span className="file-icon">
                  <Laptop size={21} />
                </span>
                <div>
                  <strong>{s.user_agent || "Неизвестное устройство"}</strong>
                  <small>
                    Вход {formatDate(s.created_at, true)} · действует до{" "}
                    {formatDate(s.expires_at)}
                  </small>
                </div>
                {s.current && <Badge tone="green">Это устройство</Badge>}
                <Button
                  variant="ghost"
                  onClick={() => setTarget({ id: s.id })}
                  aria-label={`Завершить сеанс ${s.current ? "этого устройства" : s.user_agent}`}
                >
                  <LogOut size={17} />
                  Завершить
                </Button>
              </div>
            ))
          )}
        </Card>
      </div>
      <Modal
        open={target !== null}
        onOpenChange={(open) => {
          if (!open && !busy) setTarget(null);
        }}
        title={
          target?.all ? "Завершить все сеансы?" : "Завершить сеанс устройства?"
        }
        description="Для следующего входа потребуется логин и пароль."
      >
        <footer className="dialog-actions">
          <Button
            variant="secondary"
            disabled={busy}
            onClick={() => setTarget(null)}
          >
            Отмена
          </Button>
          <Button variant="danger" busy={busy} onClick={() => void revoke()}>
            Завершить сеанс
          </Button>
        </footer>
      </Modal>
    </>
  );
}
