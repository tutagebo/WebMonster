import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { api, setCSRF } from "../api";
import { ErrorBox } from "../components/ErrorBox";
import { Loading } from "../components/Loading";
import type { Session } from "../types";

type AppContextValue = {
  session: Session;
  refresh: () => Promise<void>;
  reduced: boolean;
  toggleMotion: () => void;
};
const Context = createContext<AppContextValue | null>(null);

export function useApp() {
  const value = useContext(Context);
  if (!value) throw new Error("useApp must be used within AppProvider");
  return value;
}

export function AppProvider({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<Session>();
  const [error, setError] = useState("");
  const [reduced, setReduced] = useState(
    localStorage.getItem("michica-motion") === "reduced" ||
    window.matchMedia("(prefers-reduced-motion: reduce)").matches,
  );
  const refresh = useCallback(async () => {
    const result = await api<Session>("session");
    setCSRF(result.csrf);
    setSession(result);
    setError("");
  }, []);
  useEffect(() => {
    refresh().catch((e) => setError(e.message));
  }, [refresh]);
  useEffect(() => {
    document.documentElement.dataset.motion = reduced ? "reduced" : "full";
  }, [reduced]);
  if (!session)
    return (
      <main className="initial">
        <h1>MICHICA</h1>
        {error ? (
          <>
            <ErrorBox message={error} />
            <button onClick={() => refresh().catch((e) => setError(e.message))}>
              もう一度接続する
            </button>
          </>
        ) : (
          <Loading />
        )}
      </main>
    );
  const toggleMotion = () =>
    setReduced((v) => {
      localStorage.setItem("michica-motion", v ? "full" : "reduced");
      return !v;
    });

  return (
    <Context.Provider value={{ session, refresh, reduced, toggleMotion }}>
      {children}
    </Context.Provider>
  );
}
