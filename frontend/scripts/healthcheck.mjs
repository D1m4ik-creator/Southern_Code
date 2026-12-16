// Check Next.js and its internal API rewrite, rather than only an open TCP port.
try {
  const response = await fetch("http://127.0.0.1:3000/healthz", {
    signal: AbortSignal.timeout(3000),
  });
  if (!response.ok || (await response.json()).status !== "ok") {
    process.exitCode = 1;
  }
} catch {
  process.exitCode = 1;
}
