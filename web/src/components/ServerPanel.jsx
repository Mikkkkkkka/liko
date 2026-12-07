import { useEffect, useState } from "react";
import { api } from "../api";

export default function ServerPanel({ user, profiles }) {
  const [status, setStatus] = useState(null),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    [logs, setLogs] = useState("");
  async function refresh() {
    try {
      setStatus(await api("/server"));
      setError("");
    } catch (e) {
      setError(e.message);
    }
  }
  useEffect(() => {
    refresh();
    const timer = setInterval(refresh, 10000);
    return () => clearInterval(timer);
  }, []);
  async function action(path, body) {
    setBusy(true);
    setError("");
    try {
      await api(path, { method: "POST", body: JSON.stringify(body || {}) });
      await refresh();
    } catch (e) {
      setError(e.message);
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
                  setLogs((await api("/server/logs")).logs);
                } catch (e) {
                  setError(e.message);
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
