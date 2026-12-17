export type OpenerServers = { current: string; servers: { name: string }[] };

export type SwitchResult = { kind: "ok"; url: string } | { kind: "busy" } | { kind: "failed" };

function isServers(v: unknown): v is OpenerServers {
  if (!v || typeof v !== "object") return false;
  const o = v as Record<string, unknown>;
  return typeof o.current === "string" && Array.isArray(o.servers) && o.servers.every((s) => !!s && typeof s === "object" && typeof (s as Record<string, unknown>).name === "string");
}

export async function fetchServers(): Promise<OpenerServers | null> {
  try {
    const res = await fetch("/__opener/servers", { credentials: "same-origin", headers: { Accept: "application/json" } });
    if (!res.ok || !(res.headers.get("Content-Type") ?? "").includes("application/json")) return null;
    const body: unknown = await res.json();
    return isServers(body) ? body : null;
  } catch {
    return null;
  }
}

export async function switchServer(name: string): Promise<SwitchResult> {
  try {
    const res = await fetch("/__opener/switch", {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json", "X-Vpswatch-Write": "1", Accept: "application/json" },
      body: JSON.stringify({ name }),
      signal: AbortSignal.timeout(120_000),
    });
    if (res.status === 409) return { kind: "busy" };
    if (!res.ok) return { kind: "failed" };
    const body: unknown = await res.json();
    const url = body && typeof body === "object" ? (body as Record<string, unknown>).url : undefined;
    if (typeof url !== "string" || !url.startsWith("/") || url.startsWith("//")) return { kind: "failed" };
    return { kind: "ok", url };
  } catch {
    return { kind: "failed" };
  }
}
