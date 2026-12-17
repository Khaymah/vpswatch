import { createContext, useCallback, useContext, useEffect, useMemo, useState, type AnchorHTMLAttributes, type MouseEvent, type ReactNode } from "react";

interface Loc {
  path: string;
  search: string;
}

interface NavOpts {
  replace?: boolean;
  keepScroll?: boolean;
  state?: unknown;
}

interface Nav {
  loc: Loc;
  navigate: (to: string, opts?: NavOpts) => void;
}

const Ctx = createContext<Nav | null>(null);

function current(): Loc {
  return { path: window.location.pathname, search: window.location.search };
}

export function Router({ children }: { children: ReactNode }) {
  const [loc, setLoc] = useState<Loc>(current);
  useEffect(() => {
    const on = () => setLoc(current());
    window.addEventListener("popstate", on);
    return () => window.removeEventListener("popstate", on);
  }, []);
  const navigate = useCallback((to: string, opts?: NavOpts) => {
    if (opts?.replace) window.history.replaceState(opts?.state ?? null, "", to);
    else window.history.pushState(opts?.state ?? null, "", to);
    setLoc(current());
    if (opts?.keepScroll) return;
    document.querySelector(".content")?.scrollTo(0, 0);
    window.scrollTo(0, 0);
  }, []);
  const value = useMemo(() => ({ loc, navigate }), [loc, navigate]);
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useNav(): Nav {
  const v = useContext(Ctx);
  if (!v) throw new Error("router missing");
  return v;
}

export function useSearchParam(name: string): string | null {
  const { loc } = useNav();
  return new URLSearchParams(loc.search).get(name);
}

type LinkProps = Omit<AnchorHTMLAttributes<HTMLAnchorElement>, "href"> & { to: string; replace?: boolean };

export function Link({ to, replace, onClick, children, ...rest }: LinkProps) {
  const { navigate } = useNav();
  const handle = (e: MouseEvent<HTMLAnchorElement>) => {
    onClick?.(e);
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    navigate(to, { replace });
  };
  return (
    <a href={to} onClick={handle} {...rest}>
      {children}
    </a>
  );
}
