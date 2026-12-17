import { useEffect, useState } from "react";
import { Ltr } from "./Ltr";
import { useStatus } from "../lib/hooks";
import { dataOf } from "../lib/feed";
import { fetchCLI, updateCLI, type CLIStatus } from "../lib/opener";
import { cliNote, serverNote, type VersionNote } from "../lib/versions";
import { t } from "../i18n";

function noteText(n: VersionNote, side: "server" | "cli"): string {
  switch (n.kind) {
    case "available":
      return t(side === "server" ? "ver.serverAvailable" : "ver.cliAvailable", { v: n.version });
    case "installed":
      return t("ver.cliInstalled", { v: n.version });
    case "failed":
      return t("ver.serverFailed", { v: n.version });
    case "off":
      return t("ver.serverOff");
    default:
      return t("ver.upToDate");
  }
}

export function useVersions() {
  const status = dataOf(useStatus());
  const [cli, setCli] = useState<CLIStatus | null>(null);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState("");

  useEffect(() => {
    let live = true;
    void fetchCLI().then((v) => {
      if (live) setCli(v);
    });
    return () => {
      live = false;
    };
  }, []);

  const version = status?.version ?? "";
  const server = version ? serverNote(version, status?.update) : null;
  const laptop = cli ? cliNote(cli) : null;
  const attention = (server !== null && server.kind !== "current") || (laptop !== null && laptop.kind !== "current");

  const run = async () => {
    setBusy(true);
    setMsg("");
    const r = await updateCLI();
    setBusy(false);
    if (r.kind === "ok") {
      setCli(r.status);
      setMsg(cliNote(r.status).kind === "current" ? t("ver.cliNone") : "");
      return;
    }
    if (r.kind === "failed" && r.status) setCli(r.status);
    setMsg(r.kind === "busy" ? t("ver.cliBusy") : t("ver.cliFailed"));
  };

  return { version, updateError: status?.update?.error, server, cli, laptop, attention, busy, msg, run };
}

export type VersionsState = ReturnType<typeof useVersions>;

export function VersionRows({ v }: { v: VersionsState }) {
  if (!v.server) return null;
  return (
    <>
      <div className="ver-row">
        <span className="ver-side">{t("ver.server")}</span>
        <Ltr className="mono">{v.version}</Ltr>
        <span className="ver-note">{noteText(v.server, "server")}</span>
        {v.updateError && <span className="ver-note">{v.updateError}</span>}
      </div>
      {v.cli && v.laptop && (
        <div className="ver-row">
          <span className="ver-side">{t("ver.cli")}</span>
          <Ltr className="mono">{v.cli.version}</Ltr>
          <span className="ver-note">{noteText(v.laptop, "cli")}</span>
          {v.cli.blocked ? (
            <span className="ver-note">{t("ver.cliBlocked", { r: v.cli.blocked })}</span>
          ) : v.laptop.kind !== "installed" ? (
            <button type="button" className={`btn btn-sm ${v.laptop.kind === "available" ? "btn-primary" : "btn-ghost edge-light"}`} disabled={v.busy} onClick={() => void v.run()}>
              {v.busy ? t("ver.cliUpdating") : v.laptop.kind === "available" ? t("ver.cliUpdate", { v: v.laptop.version }) : t("ver.cliCheck")}
            </button>
          ) : null}
          {v.msg && <span className="ver-note" role="status">{v.msg}</span>}
        </div>
      )}
    </>
  );
}
