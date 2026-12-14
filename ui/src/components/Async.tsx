import type { ReactNode } from "react";
import type { FeedState } from "../lib/feed";
import { t } from "../i18n";

export function feedMessage(msg: string): string {
  switch (msg) {
    case "Cannot reach the server":
      return t("state.cantReach");
    case "Agent unavailable":
      return t("state.agentDown");
    case "Not found":
      return t("state.notFound");
    case "Invalid response from the server":
      return t("state.invalid");
  }
  const m = /^Request failed \((\d+)\)$/.exec(msg);
  return m ? t("state.requestFailed", { code: m[1]! }) : msg;
}

interface AsyncProps<T> {
  state: FeedState<T>;
  isEmpty?: (data: T) => boolean;
  emptyTitle?: string;
  emptyHint?: string;
  skeletonHeight?: number;
  errorTitle?: (message: string) => string | null;
  children: (data: T) => ReactNode;
}

export function Async<T>({ state, isEmpty, emptyTitle, emptyHint, skeletonHeight = 120, errorTitle, children }: AsyncProps<T>) {
  if (state.status === "loading") {
    return <div className="skeleton" style={{ height: skeletonHeight }} role="status" aria-label={t("state.loading")} />;
  }
  if (state.status === "error" && state.data === undefined) {
    const custom = errorTitle?.(state.message);
    return (
      <div className="state is-error" role="alert">
        <strong>{custom ?? feedMessage(state.message)}</strong>
        {!custom && <span>{t("state.retry")}</span>}
      </div>
    );
  }
  const data = state.data as T;
  const stale = state.status === "error" ? feedMessage(state.message) : null;
  if (isEmpty?.(data)) {
    return (
      <div className="state">
        <strong>{emptyTitle ?? t("state.empty")}</strong>
        {emptyHint && <span>{emptyHint}</span>}
      </div>
    );
  }
  return (
    <>
      {stale && (
        <div className="stale" role="alert">
          <i className="dot bad" />
          {t("state.stale", { msg: stale })}
        </div>
      )}
      {children(data)}
    </>
  );
}
