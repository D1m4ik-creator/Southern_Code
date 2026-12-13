export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
    this.name = "ApiError";
  }
}
export async function responseError(response: Response) {
  const text = await response.text();
  try {
    const body = JSON.parse(text);
    if (typeof body?.error?.message === "string")
      return new ApiError(
        response.status,
        body.error.code ?? "unknown",
        body.error.message,
      );
  } catch {
    /* Go may return plain text for 404, 405 and range errors. */
  }
  return new ApiError(
    response.status,
    "http_error",
    response.status >= 500
      ? "Сервер временно недоступен. Попробуйте позже."
      : text.trim().slice(0, 240) || `Ошибка запроса (${response.status}).`,
  );
}
export function errorMessage(error: unknown) {
  return error instanceof Error
    ? error.message
    : "Не удалось выполнить действие. Попробуйте ещё раз.";
}
