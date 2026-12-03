import { ErrorBoundary } from "./components/ErrorBoundary";
import { Shell } from "./components/Shell";
import { Router, useNav } from "./lib/router";
import { useSessionExpired } from "./lib/feed";
import { NAV, normalize } from "./lib/nav";
import { Dashboard } from "./pages/Dashboard";
import { CpuForensics } from "./pages/CpuForensics";
import { Memory } from "./pages/Memory";
import { Services } from "./pages/Services";
import { Health } from "./pages/Health";
import { Files } from "./pages/Files";
import { Events } from "./pages/Events";
import { Settings } from "./pages/Settings";
import { Soon } from "./pages/Soon";
import { SessionEnded } from "./pages/SessionEnded";

function RoutedPage() {
  const { loc } = useNav();
  const path = normalize(loc.path);
  switch (path) {
    case "/":
      return <Dashboard />;
    case "/cpu":
      return <CpuForensics />;
    case "/memory":
      return <Memory />;
    case "/services":
      return <Services />;
    case "/health":
      return <Health />;
    case "/files":
      return <Files />;
    case "/events":
      return <Events />;
    case "/settings":
      return <Settings />;
    default: {
      const item = NAV.find((n) => n.to === path);
      return <Soon label={item?.label ?? null} />;
    }
  }
}

function Routes() {
  const { loc } = useNav();
  return (
    <ErrorBoundary key={normalize(loc.path)}>
      <RoutedPage />
    </ErrorBoundary>
  );
}

export function App() {
  const expired = useSessionExpired();
  if (expired) return <SessionEnded />;
  return (
    <Router>
      <Shell>
        <Routes />
      </Shell>
    </Router>
  );
}
