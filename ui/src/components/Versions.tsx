import { useEffect, useState } from "react";
import { Ltr } from "./Ltr";
import { useStatus } from "../lib/hooks";
import { dataOf } from "../lib/feed";
import { fetchCLI, updateCLI, type CLIStatus } from "../lib/opener";
import { cliNote, serverNote, type VersionNote } from "../lib/versions";
import { usePopover } from "../lib/usePopover";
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

export function Versions() {
  const status = dataOf(useStatus());
  const [cli, setCli] = useState<CLIStatus | null>(null);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState("");
  const { open, setOpen, wrap, btn, pop, onBlur } = usePopover();

  useEffect(() => {
    let live = true;
    void fetchCLI().then((v) => {
      if (live) setCli(v);
    });
    return () => {
      live = false;
    };
  }, []);

  if (!status?.version) return null;
  const server = serverNote(status.version, status.update);
  const laptop = cli ? cliNote(cli) : null;
  const attention = server.kind !== "current" || (laptop !== null && laptop.kind !== "current");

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

  return (
    <div className="bell-wrap" ref={wrap} onBlur={onBlur}>
      <button ref={btn} type="button" className="chip-static ver-btn num" aria-label={t("ver.label", { v: status.version })} aria-expanded={open} aria-haspopup="dialog" onClick={() => setOpen((v) => !v)}>
        <Ltr>{status.version}</Ltr>
        {attention && <i className="dot warn" aria-hidden="true" />}
      </button>
      {open && (
        <div className="bell-pop" ref={pop} tabIndex={-1} role="dialog" aria-label={t("ver.title")}>
          <div className="bell-title">{t("ver.title")}</div>
          <div className="ver-row">
            <span className="ver-side">{t("ver.server")}</span>
            <Ltr className="mono">{status.version}</Ltr>
            <span className="ver-note">{noteText(server, "server")}</span>
            {status.update?.error && <span className="ver-note">{status.update.error}</span>}
          </div>
          {cli && laptop && (
            <div className="ver-row">
              <span className="ver-side">{t("ver.cli")}</span>
              <Ltr className="mono">{cli.version}</Ltr>
              <span className="ver-note">{noteText(laptop, "cli")}</span>
              {cli.blocked ? (
                <span className="ver-note">{t("ver.cliBlocked", { r: cli.blocked })}</span>
              ) : laptop.kind !== "installed" ? (
                <button type="button" className="btn btn-ghost edge-light btn-sm" disabled={busy} onClick={() => void run()}>
                  {busy ? t("ver.cliUpdating") : laptop.kind === "available" ? t("ver.cliUpdate", { v: laptop.version }) : t("ver.cliCheck")}
                </button>
              ) : null}
              {msg && <span className="ver-note" role="status">{msg}</span>}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
