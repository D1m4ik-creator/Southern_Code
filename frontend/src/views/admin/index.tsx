"use client";
import { useState } from "react";
import { Controller, useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Pencil, Plus, Search, UserRoundCog } from "lucide-react";
import { toast } from "sonner";
import { useSession, roleLabels } from "@/entities/user";
import { api, errorMessage, json } from "@/shared/api/client";
import type { Schema } from "@/shared/api/types";
import {
  Badge,
  Button,
  Card,
  EmptyState,
  ErrorState,
  Field,
  Input,
  Modal,
  Spinner,
} from "@/shared/ui";
import { Select } from "@/shared/ui/select";

type Account = Schema<"AdminUser">;
const usersKey = ["admin-users"] as const;
const validPassword = (value: string) => {
  const size = new TextEncoder().encode(value).length;
  return value.trim().length > 0 && size >= 12 && size <= 72;
};
const passwordMessage = "Пароль должен занимать от 12 до 72 байт UTF-8.";
const nameSchema = z
  .string()
  .trim()
  .min(1, "Введите имя.")
  .max(100, "Не больше 100 символов.");
const createSchema = z
  .object({
    name: nameSchema,
    login: z
      .string()
      .regex(
        /^[a-z][a-z0-9._-]{2,39}$/,
        "Логин: от 3 до 40 латинских символов, цифры, точка, дефис или подчёркивание.",
      ),
    role: z.enum(["mentor", "trainee"]),
    password: z.string().refine(validPassword, passwordMessage),
    supervisor: z.string(),
  })
  .superRefine((value, ctx) => {
    if (value.role === "trainee" && !value.supervisor)
      ctx.addIssue({
        code: "custom",
        path: ["supervisor"],
        message: "Выберите наставника.",
      });
  });
type CreateValues = z.infer<typeof createSchema>;
const editSchema = z.object({
  name: nameSchema,
  password: z
    .string()
    .refine((value) => !value || validPassword(value), passwordMessage),
});

function CreateAccount({
  users,
  close,
}: {
  users: Account[];
  close: () => void;
}) {
  const client = useQueryClient();
  const form = useForm<CreateValues>({
    resolver: zodResolver(createSchema),
    defaultValues: {
      name: "",
      login: "",
      password: "",
      role: "mentor",
      supervisor: "",
    },
  });
  const role = useWatch({ control: form.control, name: "role" });
  const mentors = users.filter((user) => user.role === "mentor");
  return (
    <form
      className="stack"
      noValidate
      onSubmit={form.handleSubmit(async (values) => {
        try {
          await api<Account>(
            "/admin/users",
            json("POST", {
              login: values.login,
              name: values.name,
              role: values.role,
              password: values.password,
              ...(values.role === "trainee"
                ? { supervisor: values.supervisor }
                : {}),
            } satisfies Schema<"AdminCreateUserInput">),
          );
          await client.invalidateQueries({ queryKey: usersKey });
          form.reset();
          close();
          toast.success("Пользователь создан");
        } catch (error) {
          form.setError("root", { message: errorMessage(error) });
        }
      })}
    >
      <Field label="Имя" error={form.formState.errors.name?.message}>
        <Input autoComplete="off" {...form.register("name")} />
      </Field>
      <Field label="Логин" error={form.formState.errors.login?.message}>
        <Input
          autoComplete="off"
          autoCapitalize="none"
          {...form.register("login")}
        />
      </Field>
      <Controller
        name="role"
        control={form.control}
        render={({ field }) => (
          <Field label="Роль">
            <Select
              label="Роль нового пользователя"
              value={field.value}
              onValueChange={field.onChange}
              ref={field.ref}
              onBlur={field.onBlur}
              options={[
                { value: "mentor", label: "Наставник" },
                { value: "trainee", label: "Стажёр" },
              ]}
            />
          </Field>
        )}
      />
      {role === "trainee" && (
        <Controller
          name="supervisor"
          control={form.control}
          render={({ field, fieldState }) => (
            <Field label="Наставник" error={fieldState.error?.message}>
              <Select
                label="Наставник нового стажёра"
                value={field.value}
                onValueChange={field.onChange}
                ref={field.ref}
                onBlur={field.onBlur}
                options={[
                  { value: "", label: "Выберите наставника" },
                  ...mentors.map((mentor) => ({
                    value: mentor.login,
                    label: mentor.name,
                  })),
                ]}
              />
            </Field>
          )}
        />
      )}
      {role === "trainee" && !mentors.length && (
        <p className="notice notice--amber">Сначала создайте наставника.</p>
      )}
      <Field
        label="Пароль"
        error={form.formState.errors.password?.message}
        hint="От 12 до 72 байт UTF-8."
      >
        <Input
          type="password"
          autoComplete="new-password"
          {...form.register("password")}
        />
      </Field>
      {form.formState.errors.root && (
        <p className="field-error" role="alert">
          {form.formState.errors.root.message}
        </p>
      )}
      <Button type="submit" busy={form.formState.isSubmitting}>
        Создать пользователя
      </Button>
    </form>
  );
}

function EditAccount({
  account,
  close,
}: {
  account: Account;
  close: () => void;
}) {
  const client = useQueryClient();
  const builtIn = account.login === "mentor" || account.login === "trainee";
  const form = useForm<z.infer<typeof editSchema>>({
    resolver: zodResolver(editSchema),
    defaultValues: { name: account.name, password: "" },
  });
  return (
    <form
      className="stack"
      noValidate
      onSubmit={form.handleSubmit(async (values) => {
        try {
          await api<Account>(
            `/admin/users/${encodeURIComponent(account.login)}`,
            json("PATCH", {
              name: values.name,
              ...(!builtIn && values.password
                ? { password: values.password }
                : {}),
            } satisfies Schema<"AdminUpdateUserInput">),
          );
          await client.invalidateQueries({ queryKey: usersKey });
          form.reset();
          close();
          toast.success("Пользователь обновлён");
        } catch (error) {
          form.setError("root", { message: errorMessage(error) });
        }
      })}
    >
      <Field
        label="Имя пользователя"
        error={form.formState.errors.name?.message}
      >
        <Input {...form.register("name")} />
      </Field>
      {builtIn ? (
        <p className="muted">
          Пароль встроенной учётной записи меняется в окружении сервера.
        </p>
      ) : (
        <Field
          label="Новый пароль"
          error={form.formState.errors.password?.message}
          hint="Оставьте пустым, чтобы сохранить текущий пароль."
        >
          <Input
            type="password"
            autoComplete="new-password"
            {...form.register("password")}
          />
        </Field>
      )}
      {form.formState.errors.root && (
        <p className="field-error" role="alert">
          {form.formState.errors.root.message}
        </p>
      )}
      <Button type="submit" busy={form.formState.isSubmitting}>
        Сохранить изменения
      </Button>
    </form>
  );
}

function AssignMentor({
  account,
  users,
  close,
}: {
  account: Account;
  users: Account[];
  close: () => void;
}) {
  const client = useQueryClient();
  const [mentor, setMentor] = useState(account.supervisor ?? ""),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  return (
    <form
      className="stack"
      onSubmit={async (event) => {
        event.preventDefault();
        if (!mentor || busy) return;
        setBusy(true);
        setError("");
        try {
          await api<Account>(
            `/admin/trainees/${encodeURIComponent(account.login)}/mentor`,
            json("PUT", { mentor } satisfies Schema<"AdminAssignMentorInput">),
          );
          await client.invalidateQueries({ queryKey: usersKey });
          close();
          toast.success("Наставник назначен");
        } catch (error) {
          setError(errorMessage(error));
        } finally {
          setBusy(false);
        }
      }}
    >
      <Field label="Наставник стажёра">
        <Select
          label="Новый наставник"
          value={mentor}
          onValueChange={setMentor}
          options={[
            { value: "", label: "Выберите наставника" },
            ...users
              .filter((user) => user.role === "mentor")
              .map((user) => ({ value: user.login, label: user.name })),
          ]}
        />
      </Field>
      <p className="notice">
        Стажёр и его задания перейдут выбранному наставнику. План обучения
        сохранится.
      </p>
      {error && (
        <p className="field-error" role="alert">
          {error}
        </p>
      )}
      <Button
        type="submit"
        disabled={!mentor || mentor === account.supervisor}
        busy={busy}
      >
        Подтвердить назначение
      </Button>
    </form>
  );
}

export function AdminView() {
  const { data: session } = useSession();
  const users = useQuery({
    queryKey: usersKey,
    queryFn: () => api<Account[]>("/admin/users"),
    enabled: session?.role === "admin",
  });
  const [search, setSearch] = useState(""),
    [role, setRole] = useState(""),
    [create, setCreate] = useState(false),
    [edit, setEdit] = useState<Account | null>(null),
    [assignment, setAssignment] = useState<Account | null>(null);
  if (session?.role !== "admin") return null;
  const accounts = users.data ?? [];
  const filtered = accounts.filter(
    (user) =>
      (!role || user.role === role) &&
      `${user.name} ${user.login}`
        .toLocaleLowerCase()
        .includes(search.toLocaleLowerCase()),
  );
  return (
    <>
      <header className="page-header">
        <div>
          <h1>Пользователи</h1>
          <p>Учётные записи, доступ к платформе и распределение стажёров.</p>
        </div>
        <Button onClick={() => setCreate(true)}>
          <Plus size={17} />
          Добавить пользователя
        </Button>
      </header>
      <div className="dashboard-grid">
        {[
          { role: "mentor", label: "Наставников" },
          { role: "trainee", label: "Стажёров" },
          { role: "", label: "Всего пользователей" },
        ].map((item) => (
          <Card className="metric-card" key={item.role}>
            <span>{item.label}</span>
            <strong>
              {
                accounts.filter((user) => !item.role || user.role === item.role)
                  .length
              }
            </strong>
          </Card>
        ))}
      </div>
      <Card>
        <div className="list-toolbar">
          <div className="search-input">
            <Search size={17} />
            <Input
              aria-label="Поиск пользователей"
              placeholder="Найти по имени или логину"
              value={search}
              onChange={(event) => setSearch(event.target.value)}
            />
          </div>
          <Select
            label="Роль пользователя"
            className="filter-select"
            value={role}
            onValueChange={setRole}
            options={[
              { value: "", label: "Все роли" },
              ...Object.entries(roleLabels).map(([value, label]) => ({
                value,
                label,
              })),
            ]}
          />
        </div>
        {users.isPending ? (
          <Spinner />
        ) : users.isError ? (
          <ErrorState error={users.error} retry={() => void users.refetch()} />
        ) : !filtered.length ? (
          <EmptyState
            title="Пользователи не найдены"
            description="Измените поиск или добавьте нового пользователя."
          />
        ) : (
          <div className="table-scroll">
            <table className="task-table admin-table">
              <thead>
                <tr>
                  <th>Пользователь</th>
                  <th>Роль</th>
                  <th>Наставник</th>
                  <th>Действия</th>
                </tr>
              </thead>
              <tbody>
                {filtered.map((user) => (
                  <tr key={user.login}>
                    <td>
                      <strong>{user.name}</strong>
                      <small className="muted admin-login">{user.login}</small>
                    </td>
                    <td>
                      <Badge>{roleLabels[user.role]}</Badge>
                    </td>
                    <td>
                      {user.supervisor
                        ? (accounts.find(
                            (mentor) => mentor.login === user.supervisor,
                          )?.name ?? user.supervisor)
                        : "—"}
                    </td>
                    <td>
                      <div className="admin-actions">
                        {user.role !== "admin" ? (
                          <>
                            <Button
                              variant="ghost"
                              className="icon-button"
                              aria-label={`Изменить пользователя ${user.login}`}
                              onClick={() => setEdit(user)}
                            >
                              <Pencil size={16} />
                            </Button>
                            {user.role === "trainee" && (
                              <Button
                                variant="secondary"
                                aria-label={`Назначить наставника ${user.login}`}
                                onClick={() => setAssignment(user)}
                              >
                                <UserRoundCog size={16} />
                                Наставник
                              </Button>
                            )}
                          </>
                        ) : (
                          <span className="muted small">
                            Управление через сервер
                          </span>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
      <Modal
        open={create}
        onOpenChange={setCreate}
        title="Новый пользователь"
        description="Создайте наставника или стажёра с доступом к платформе."
      >
        {create && (
          <CreateAccount users={accounts} close={() => setCreate(false)} />
        )}
      </Modal>
      <Modal
        open={!!edit}
        onOpenChange={(open) => {
          if (!open) setEdit(null);
        }}
        title="Редактирование пользователя"
        description={edit?.login}
      >
        {edit && (
          <EditAccount
            key={edit.login}
            account={edit}
            close={() => setEdit(null)}
          />
        )}
      </Modal>
      <Modal
        open={!!assignment}
        onOpenChange={(open) => {
          if (!open) setAssignment(null);
        }}
        title="Назначение наставника"
        description={assignment?.name}
      >
        {assignment && (
          <AssignMentor
            key={assignment.login}
            account={assignment}
            users={accounts}
            close={() => setAssignment(null)}
          />
        )}
      </Modal>
    </>
  );
}
