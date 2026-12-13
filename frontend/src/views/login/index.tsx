"use client";
import Link from "next/link";
import { useEffect } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { useQueryClient } from "@tanstack/react-query";
import { ArrowRight, Check, LockKeyhole } from "lucide-react";
import { useSession, sessionKey } from "@/entities/user";
import {
  api,
  broadcastSessionChange,
  errorMessage,
  json,
} from "@/shared/api/client";
import type { Schema } from "@/shared/api/types";
import { safeNext } from "@/shared/lib/utils";
import { Button, Field, Input } from "@/shared/ui";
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
    if (session.data) router.replace(next);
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
      router.replace(next);
    } catch (error) {
      form.setError("root", { message: errorMessage(error) });
    }
  }
  return (
    <main className="login-page">
      <section className="login-story">
        <Link className="brand" href="/tasks">
          <span className="brand-mark">Т</span>
          <span>
            <strong>Техно</strong>
            <small>Гидропривод</small>
          </span>
        </Link>
        <div className="login-story-copy">
          <span className="badge badge--green">Знания, которые работают</span>
          <h1>
            От чертежа —<br />к самостоятельному
            <br />
            решению.
          </h1>
          <p>
            Рабочее пространство, где опыт наставника и помощь ИИ поддерживают
            каждый шаг.
          </p>
          <div className="login-steps">
            {[
              "Понятные этапы и критерии",
              "Помощь по документам задания",
              "Обратная связь от наставника",
            ].map((s) => (
              <span key={s}>
                <Check size={17} />
                {s}
              </span>
            ))}
          </div>
        </div>
        <div className="engineering-art" aria-hidden="true">
          <div />
          <div />
          <div />
          <i />
          <i />
        </div>
        <small className="login-caption">
          Платформа наставничества · Southern Code
        </small>
      </section>
      <section className="login-form-area">
        <div className="login-form">
          <span className="login-icon">
            <LockKeyhole size={23} />
          </span>
          <h2>С возвращением</h2>
          <p className="muted">Войдите в своё рабочее пространство.</p>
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
                placeholder="Ваш логин"
                {...form.register("login")}
              />
            </Field>
            <Field
              label="Пароль"
              htmlFor="password"
              error={form.formState.errors.password?.message}
            >
              <Input
                id="password"
                type="password"
                autoComplete="current-password"
                placeholder="Введите пароль"
                {...form.register("password")}
              />
            </Field>
            {form.formState.errors.root && (
              <p className="field-error" role="alert">
                {form.formState.errors.root.message}
              </p>
            )}
            <Button
              type="submit"
              busy={form.formState.isSubmitting}
              className="full-width"
            >
              Войти
              <ArrowRight size={17} />
            </Button>
          </form>
          <p className="login-help">
            Учётную запись выдаёт наставник или администратор платформы.
          </p>
        </div>
      </section>
    </main>
  );
}
