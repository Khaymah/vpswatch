import type { ReactNode } from "react";
import type { FeedState } from "../lib/feed";

interface AsyncProps<T> {
  state: FeedState<T>;
  isEmpty?: (data: T) => boolean;
  emptyTitle?: string;
  emptyHint?: string;
  skeletonHeight?: number;
  children: (data: T) => ReactNode;
}

export function Async<T>({ state, isEmpty, emptyTitle = "Nothing to show yet", emptyHint, skeletonHeight = 120, children }: AsyncProps<T>) {
  if (state.status === "loading") {
    return <div className="skeleton" style={{ height: skeletonHeight }} role="status" aria-label="Loading" />;
  }
  if (state.status === "error" && state.data === undefined) {
    return (
      <div className="state is-error" role="alert">
        <strong>{state.message}</strong>
        <span>Retrying automatically.</span>
      </div>
    );
  }
  const data = state.data as T;
  const stale = state.status === "error" ? state.message : null;
  if (isEmpty?.(data)) {
    return (
      <div className="state">
        <strong>{emptyTitle}</strong>
        {emptyHint && <span>{emptyHint}</span>}
      </div>
    );
  }
  return (
    <>
      {stale && (
        <div className="stale" role="alert">
          <i className="dot bad" />
          {stale}. Showing the last data received.
        </div>
      )}
      {children(data)}
    </>
  );
}
