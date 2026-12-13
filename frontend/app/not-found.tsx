import Link from "next/link";
export default function NotFound() {
  return (
    <main className="standalone-state">
      <span className="eyebrow">404</span>
      <h1>Такой страницы нет</h1>
      <p>Возможно, ссылка изменилась или страница больше недоступна.</p>
      <Link className="button" href="/tasks">
        К заданиям
      </Link>
    </main>
  );
}
