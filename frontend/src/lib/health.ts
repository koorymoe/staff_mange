export type ServiceHealth =
  | { status: "ok" }
  | { status: "degraded" }
  | { status: "unreachable" };

export async function fetchHealth(): Promise<ServiceHealth> {
  let response: Response;
  try {
    response = await fetch("/api/health", { cache: "no-store" });
  } catch {
    return { status: "unreachable" };
  }
  let body: unknown;
  try {
    body = await response.json();
  } catch {
    return { status: "unreachable" };
  }
  const reported = body && typeof body === "object" ? (body as { status?: unknown }).status : undefined;
  if (response.ok && reported === "ok") return { status: "ok" };
  if (response.status === 503 && reported === "degraded") return { status: "degraded" };
  return { status: "unreachable" };
}
