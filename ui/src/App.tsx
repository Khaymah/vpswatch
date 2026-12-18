import { useEffect } from "react";
import { ErrorBoundary } from "./components/ErrorBoundary";
import { Shell } from "./components/Shell";
import { Router, useNav } from "./lib/router";
import { useSessionExpired } from "./lib/feed";
import { legacyAppPath, normalize } from "./lib/nav";
import { useLang } from "./i18n";
import { Apps } from "./pages/Apps";
import { CpuForensics } from "./pages/CpuForensics";
import { Events } from "./pages/Events";
import { Files } from "./pages/Files";
import { Logs } from "./pages/Logs";
import { Health } from "./pages/Health";
import { Home } from "./pages/Home";
import { Memory } from "./pages/Memory";
import { Report } from "./pages/Report";
import { Security } from "./pages/Security";
import { Services } from "./pages/Services";
import { SessionEnded } from "./pages/SessionEnded";
import { Settings } from "./pages/Settings";
import { Chat } from "./pages/Chat";
import { Actions } from "./pages/Actions";
import { Soon } from "./pages/Soon";

function AppRedirect() {
  const { loc, navigate } = useNav();
  const to = legacyAppPath(loc.search);
  useEffect(() => {
    navigate(to, { replace: true });
  }, [to, navigate]);
  return null;
}

function RoutedPage() {
  const { loc } = useNav();
  switch (normalize(loc.path)) {
    case "/":
      return <Home />;
    case "/apps":
      return <Apps />;
    case "/app":
      return <AppRedirect />;
    case "/security":
      return <Security />;
    case "/logs":
      return <Logs />;
    case "/files":
      return <Files />;
    case "/report":
      return <Report />;
    case "/settings":
      return <Settings />;
    case "/chat":
      return <Chat />;
    case "/actions":
      return <Actions />;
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
