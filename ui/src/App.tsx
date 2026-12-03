import { ErrorBoundary } from "./components/ErrorBoundary";
import { Shell } from "./components/Shell";
import { Router, useNav } from "./lib/router";
import { useSessionExpired } from "./lib/feed";
import { normalize } from "./lib/nav";
import { useLang } from "./i18n";
import { Apps } from "./pages/Apps";
import { AppDetail } from "./pages/AppDetail";
import { CpuForensics } from "./pages/CpuForensics";
import { Events } from "./pages/Events";
import { Files } from "./pages/Files";
import { Health } from "./pages/Health";
import { Home } from "./pages/Home";
import { Memory } from "./pages/Memory";
import { Report } from "./pages/Report";
import { Security } from "./pages/Security";
import { Services } from "./pages/Services";
import { SessionEnded } from "./pages/SessionEnded";
import { Settings } from "./pages/Settings";
import { Soon } from "./pages/Soon";

function RoutedPage() {
  const { loc } = useNav();
  switch (normalize(loc.path)) {
    case "/":
      return <Home />;
    case "/apps":
      return <Apps />;
    case "/app":
      return <AppDetail />;
    case "/security":
      return <Security />;
    case "/files":
      return <Files />;
    case "/report":
      return <Report />;
    case "/settings":
      return <Settings />;
    case "/cpu":
      return <CpuForensics />;
    case "/memory":
      return <Memory />;
    case "/services":
      return <Services />;
    case "/health":
      return <Health />;
    case "/events":
      return <Events />;
    default:
      return <Soon label={null} />;
  }
}

function Routes() {
  const { loc } = useNav();
  return (
    <ErrorBoundary key={`${normalize(loc.path)}`}>
      <RoutedPage />
    </ErrorBoundary>
  );
}

export function App() {
  const lang = useLang();
  const expired = useSessionExpired();
  if (expired) return <SessionEnded key={lang} />;
  return (
    <Router key={lang}>
      <Shell>
        <Routes />
      </Shell>
    </Router>
  );
}
