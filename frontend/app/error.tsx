"use client";
import { Button } from "@/shared/ui";
export default function ErrorPage({ reset }: { reset: () => void }) {
  return (
    <main className="standalone-state">
      <h1>Не удалось открыть страницу</h1>
      <p>
        Попробуйте ещё раз. Сохранённые на сервере результаты останутся в
        задании.
      </p>
      <Button onClick={reset}>Повторить</Button>
    </main>
  );
}
