import type { User, Profile } from "../types";
import { useEffect, useState } from "react";
import { api, errorMessage } from "../api";

interface ServerStatus {
  available: boolean;
  state: string;
  profileId?: string;
  revision?: string;
}

interface ServerPanelProps {
  user: User;
  profiles: Profile[];
}

export default function ServerPanel({ user, profiles }: ServerPanelProps) {
  const [status, setStatus] = useState<ServerStatus | null>(null),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    [logs, setLogs] = useState("");
  async function refresh() {
    try {
      setStatus(await api<ServerStatus>("/server"));
      setError("");
    } catch (e) {
      setError(errorMessage(e));
    }
  }
  useEffect(() => {
    refresh();
    const timer = setInterval(refresh, 10000);
    return () => clearInterval(timer);
  }, []);
  async function action(path: string, body?: { id: string; revision: number }) {
    setBusy(true);
    setError("");
    try {
      await api(path, { method: "POST", body: JSON.stringify(body || {}) });
      await refresh();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="panel">
      <h2>Сервер</h2>
      {status && (
        <p>
          Состояние: {status.state}{" "}
          {status.profileId &&
            `· ${status.profileId}, редакция ${status.revision}`}
        </p>
      )}
      {error && <p className="error">{error}</p>}
      {user.role === "admin" && (
        <>
          <div className="user-row">
            <button disabled={busy} onClick={() => action("/server/stop")}>
              Остановить
            </button>
            <button
              className="secondary"
              disabled={busy}
              onClick={async () => {
                try {
                  setLogs((await api<{ logs: string }>("/server/logs")).logs);
                } catch (e) {
                  setError(errorMessage(e));
                }
              }}
            >
              Показать логи
            </button>
          </div>
          {profiles.map((p) => (
            <div className="user-row" key={p.id}>
              <span>
                {p.configuration.name} · редакция {p.revision}
              </span>
              <button
                disabled={busy}
                onClick={() =>
                  action("/server/apply", { id: p.id, revision: p.revision })
                }
              >
                Запустить / применить
              </button>
            </div>
          ))}
          {busy && (
            <p>Выполняется операция. Это может занять несколько минут…</p>
          )}
          {logs && (
            <pre
              style={{
                whiteSpace: "pre-wrap",
                overflowWrap: "anywhere",
                maxHeight: 400,
                overflow: "auto",
              }}
            >
              {logs}
            </pre>
          )}
        </>
      )}
    </section>
  );
}
