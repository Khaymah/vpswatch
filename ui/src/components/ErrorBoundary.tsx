import { Component, type ErrorInfo, type ReactNode } from "react";
import { t } from "../i18n";

interface State {
  failed: boolean;
}

export class ErrorBoundary extends Component<{ children: ReactNode }, State> {
  state: State = { failed: false };

  static getDerivedStateFromError(): State {
    return { failed: true };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error("page crashed", error, info.componentStack);
  }

  render() {
    if (!this.state.failed) return this.props.children;
    return (
      <div className="soon-page">
        <div className="state is-error" role="alert">
          <strong>{t("state.crashTitle")}</strong>
          <span>{t("state.crashHint")}</span>
          <button type="button" className="btn btn-ghost edge-light" onClick={() => window.location.reload()}>
            {t("common.reload")}
          </button>
        </div>
      </div>
    );
  }
}
