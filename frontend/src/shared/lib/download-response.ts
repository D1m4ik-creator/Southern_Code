export async function downloadResponse(response: Response, fallback: string) {
  const disposition = response.headers.get("Content-Disposition") ?? "";
  const encoded = /filename\*\s*=\s*UTF-8''([^;]+)/i.exec(disposition)?.[1];
  let name =
    /filename\s*=\s*"([^"]+)"/i.exec(disposition)?.[1] ??
    /filename\s*=\s*([^;]+)/i.exec(disposition)?.[1]?.trim() ??
    fallback;
  if (encoded) {
    try {
      name = decodeURIComponent(encoded);
    } catch {
      /* use the plain filename */
    }
  }
  name = name.replace(/[\\/\u0000-\u001f]/g, "_") || fallback;
  const blob = await response.blob();
  if (!blob.size)
    throw new Error("Сервер вернул пустой файл. Попробуйте ещё раз.");
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = name;
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
