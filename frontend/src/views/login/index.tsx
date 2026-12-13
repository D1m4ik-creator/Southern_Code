"use client";
import Link from "next/link";
import { useEffect, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { useQueryClient } from "@tanstack/react-query";
import { Eye, EyeOff } from "lucide-react";
import { useSession, sessionKey, workspaceDestination } from "@/entities/user";
import {
  api,
  broadcastSessionChange,
  errorMessage,
  json,
} from "@/shared/api/client";
import type { Schema } from "@/shared/api/types";
import { safeNext } from "@/shared/lib/utils";
import { Button, Field, Input } from "@/shared/ui";
import { GradientBlinds } from "@/shared/ui/gradient-blinds";
import "./auth.css";
import { Brand } from "@/shared/ui/brand";
import { ThemeToggle } from "@/shared/ui/theme-toggle";

const GRADIENT_COLORS = ["#101214", "#00a442", "#b0f2c8"];
const schema = z.object({
  login: z
    .string()
    .regex(
      /^[a-z][a-z0-9._-]{2,39}$/,
      "Введите логин: от 3 до 40 латинских символов.",
    ),
  password: z.string().min(1, "Введите пароль."),
});
type Values = z.infer<typeof schema>;
export function LoginView() {
  const [showPassword, setShowPassword] = useState(false);
  const router = useRouter(),
    params = useSearchParams(),
    client = useQueryClient();
  const session = useSession();
  const next = safeNext(params.get("next"));
  const form = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: { login: "", password: "" },
  });
  useEffect(() => {
    if (session.data) router.replace(workspaceDestination(session.data, next));
  }, [session.data, next, router]);
  async function submit(values: Values) {
    try {
      const result = await api<Schema<"Session">>(
        "/auth/login",
        json("POST", values),
      );
      client.clear();
      client.setQueryData(sessionKey, result.user);
      broadcastSessionChange();
      router.replace(workspaceDestination(result.user, next));
    } catch (error) {
      form.setError("root", { message: errorMessage(error) });
    }
  }
  return (
    <main className="auth-layout">
      <aside className="auth-visual" aria-label="FOOLSTACK — Гидропривод">
        <div className="auth-visual__bg" aria-hidden="true">
          <GradientBlinds
            gradientColors={GRADIENT_COLORS}
            angle={15}
            noise={0.15}
            blindCount={20}
            blindMinWidth={40}
            spotlightRadius={1}
            spotlightSoftness={1.1}
            spotlightOpacity={0.85}
            mouseDampening={0.15}
            shineDirection="left"
            mixBlendMode="lighten"
          />
        </div>
        <Link
          className="brand auth-visual__brand"
          href="/login"
          aria-label="FOOLSTACK — страница входа"
        >
          <Brand />
        </Link>
        <div className="auth-visual__footer">
          <p className="auth-visual__quote">
            От чертежа — к самостоятельному решению.
          </p>
          <p className="auth-visual__wordmark auth-visual__wordmark--foolstack">
            FOOLSTACK
          </p>
          <span className="auth-visual__caption">
            Платформа наставничества · Гидропривод
          </span>
        </div>
      </aside>
      <section className="auth-panel" aria-labelledby="auth-title">
        <div className="auth-theme-control">
          <ThemeToggle compact />
        </div>
        <div className="auth-card">
          <h1 id="auth-title" className="auth-card__title">
            С возвращением
          </h1>
          <p className="auth-card__subtitle">Войдите, чтобы продолжить</p>
          <form onSubmit={form.handleSubmit(submit)} noValidate>
            <Field
              label="Логин"
              htmlFor="login"
              error={form.formState.errors.login?.message}
            >
              <Input
                id="login"
                autoComplete="username"
                autoCapitalize="none"
                placeholder="Логин"
                {...form.register("login")}
              />
            </Field>
            <div className="field">
              <label htmlFor="password">Пароль</label>
              <div className="auth-password">
                <Input
                  id="password"
                  type={showPassword ? "text" : "password"}
                  autoComplete="current-password"
                  placeholder="Пароль"
                  aria-invalid={!!form.formState.errors.password}
                  aria-describedby={
                    form.formState.errors.password ? "password-hint" : undefined
                  }
                  {...form.register("password")}
                />
                <button
                  type="button"
                  className="auth-password__toggle"
                  aria-label={
                    showPassword ? "Скрыть пароль" : "Показать пароль"
                  }
                  aria-pressed={showPassword}
                  onClick={() => setShowPassword((visible) => !visible)}
                >
                  {showPassword ? <EyeOff size={19} /> : <Eye size={19} />}
                </button>
              </div>
              {form.formState.errors.password && (
                <small id="password-hint" className="field-error" role="alert">
                  {form.formState.errors.password.message}
                </small>
              )}
            </div>
            {form.formState.errors.root && (
              <p className="field-error" role="alert">
                {form.formState.errors.root.message}
              </p>
            )}
            <Button
              type="submit"
              busy={form.formState.isSubmitting}
              className="auth-submit"
            >
              Войти
            </Button>
          </form>
          <p className="auth-help">
            Учётную запись выдаёт наставник или администратор платформы.
          </p>
        </div>
        <span className="auth-panel__footer">FOOLSTACK · Гидропривод</span>
      </section>
    </main>
  );
}
