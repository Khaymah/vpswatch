export type OpenerServers = { current: string; servers: { name: string }[] };

export type CLIStatus = { version: string; latest?: string; installed?: string; checked_at: string; error?: string; blocked?: string };

export type CLIUpdateResult = { kind: "ok"; status: CLIStatus } | { kind: "busy" } | { kind: "failed"; status?: CLIStatus };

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

function isCLI(v: unknown): v is CLIStatus {
  return !!v && typeof v === "object" && typeof (v as Record<string, unknown>).version === "string";
}

export async function fetchCLI(): Promise<CLIStatus | null> {
  try {
    const res = await fetch("/__opener/cli", { credentials: "same-origin", headers: { Accept: "application/json" } });
    if (!res.ok || !(res.headers.get("Content-Type") ?? "").includes("application/json")) return null;
    const body: unknown = await res.json();
    return isCLI(body) ? body : null;
  } catch {
    return null;
  }
}

export async function updateCLI(): Promise<CLIUpdateResult> {
  try {
    const res = await fetch("/__opener/update", {
      method: "POST",
      credentials: "same-origin",
      headers: { "X-Vpswatch-Write": "1", Accept: "application/json" },
      signal: AbortSignal.timeout(660_000),
    });
    if (res.status === 409) return { kind: "busy" };
    const body: unknown = await res.json().catch(() => null);
    const status = body && typeof body === "object" ? (body as Record<string, unknown>).status : undefined;
    if (!res.ok) return { kind: "failed", status: isCLI(status) ? status : undefined };
    return isCLI(status) ? { kind: "ok", status } : { kind: "failed" };
  } catch {
    return { kind: "failed" };
  }
}
