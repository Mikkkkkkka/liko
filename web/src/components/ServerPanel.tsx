import type { User, Profile } from "../types";
import { useEffect, useState } from "react";
import { api, errorMessage } from "../api";
import { selectWorld } from "./worldSelection";

interface ServerStatus {
  available: boolean;
  state: string;
  profileId?: string;
  revision?: string;
  health?: string;
  world?: string;
}

interface World {
  name: string;
  seed: string;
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
  const [revisions, setRevisions] = useState<Record<string, number>>({});
  const [downloading, setDownloading] = useState(false);
  const [worlds, setWorlds] = useState<Record<string, World[]>>({});
  const [selectedWorlds, setSelectedWorlds] = useState<Record<string, string>>(
    {},
  );
  const [worldName, setWorldName] = useState<Record<string, string>>({});
  const [worldSeed, setWorldSeed] = useState<Record<string, string>>({});
  async function loadWorlds() {
    const entries = await Promise.all(
      profiles.map(
        async (p) =>
          [
            p.id,
            await api<World[]>(`/profiles/${encodeURIComponent(p.id)}/worlds`),
          ] as const,
      ),
    );
    setWorlds(Object.fromEntries(entries));
  }
  useEffect(() => {
    loadWorlds().catch((e) => setError(errorMessage(e)));
  }, [profiles]);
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
  async function action(
    path: string,
    body?: { id: string; revision: number; world: string },
  ) {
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
  async function downloadPrism() {
    setDownloading(true); setError("");
    try {
      const response = await fetch("/api/server/prism.zip");
      if (!response.ok) { const result = await response.json().catch(() => ({})); throw new Error(result.error || "Не удалось скачать сборку"); }
      const blob = await response.blob();
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      const header = response.headers.get("Content-Disposition") || "";
      link.download = header.match(/filename="([^"]+)"/)?.[1] || "liko-prism.zip";
      document.body.appendChild(link); link.click(); link.remove();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    } catch (e) { setError(errorMessage(e)); } finally { setDownloading(false); }
  }
  return (
    <section className="panel">
      <h2>Сервер</h2>
      {status && (
        <p>
          Состояние: {status.state}{" "}
          {status.profileId &&
            `· ${status.profileId}, редакция ${status.revision}`}
          {status.world && ` · мир ${status.world}`}
          {status.state === "running" &&
            ` · ${status.health === "healthy" ? "готов к подключениям" : status.health === "starting" ? "запускается" : status.health === "unhealthy" ? "проверка готовности не пройдена" : "готовность неизвестна"}`}
        </p>
      )}
      {error && <p className="error">{error}</p>}
      {status?.state === "running" && <p><button type="button" className="secondary" disabled={downloading} onClick={downloadPrism}>{downloading ? "Подготавливаем сборку…" : "Скачать для Prism Launcher"}</button></p>}
      {user.role !== "player" &&
        profiles.map((p) => (
          <form
            key={p.id}
            onSubmit={async (e) => {
              e.preventDefault();
              try {
                await api(`/profiles/${encodeURIComponent(p.id)}/worlds`, {
                  method: "POST",
                  body: JSON.stringify({
                    name: worldName[p.id] || "",
                    seed: worldSeed[p.id] || "",
                  }),
                });
                setWorldName({ ...worldName, [p.id]: "" });
                setWorldSeed({ ...worldSeed, [p.id]: "" });
                await loadWorlds();
              } catch (e) {
                setError(errorMessage(e));
              }
            }}
          >
            <h3>Новый мир: {p.configuration.name}</h3>
            <label>
              Имя (латинские буквы, цифры, - и _)
              <input
                required
                pattern="[A-Za-z0-9][A-Za-z0-9_-]{0,47}"
                value={worldName[p.id] || ""}
                onChange={(e) =>
                  setWorldName({ ...worldName, [p.id]: e.target.value })
                }
              />
            </label>
            <label>
              Seed (необязательно)
              <input
                value={worldSeed[p.id] || ""}
                onChange={(e) =>
                  setWorldSeed({ ...worldSeed, [p.id]: e.target.value })
                }
                maxLength={128}
              />
            </label>
            <button disabled={busy}>Создать мир</button>
          </form>
        ))}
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
              <select
                aria-label={`Редакция ${p.configuration.name}`}
                value={revisions[p.id] ?? p.revision}
                onChange={(e) =>
                  setRevisions({ ...revisions, [p.id]: Number(e.target.value) })
                }
              >
                {Array.from(
                  { length: p.revision },
                  (_, i) => p.revision - i,
                ).map((number) => (
                  <option key={number} value={number}>
                    Редакция {number}
                  </option>
                ))}
              </select>
              <select
                aria-label={`Мир ${p.configuration.name}`}
                value={selectWorld(
                  worlds[p.id],
                  selectedWorlds[p.id],
                  status?.profileId === p.id ? status.world : undefined,
                )}
                onChange={(e) =>
                  setSelectedWorlds({
                    ...selectedWorlds,
                    [p.id]: e.target.value,
                  })
                }
              >
                {!worlds[p.id]?.length && (
                  <option value="">Нет доступных миров</option>
                )}
                {(worlds[p.id] || []).map((w) => (
                  <option key={w.name} value={w.name}>
                    {w.name}
                  </option>
                ))}
              </select>
              <button
                disabled={busy || !worlds[p.id]?.length}
                onClick={() =>
                  action("/server/apply", {
                    id: p.id,
                    revision: revisions[p.id] ?? p.revision,
                    world: selectWorld(
                      worlds[p.id],
                      selectedWorlds[p.id],
                      status?.profileId === p.id ? status.world : undefined,
                    ),
                  })
                }
              >
                Запустить / применить
              </button>
            </div>
          ))}
          {profiles.map((p) => (
            <div key={`delete-${p.id}`}>
              <h3>Миры: {p.configuration.name}</h3>
              {(worlds[p.id] || []).map((world) => (
                <div className="user-row" key={world.name}>
                  <span>{world.name}</span>
                  <button
                    className="secondary"
                    disabled={busy || status?.state === "running"}
                    onClick={async () => {
                      if (
                        !window.confirm(
                          `Удалить мир «${world.name}» из профиля «${p.configuration.name}»? Его файлы будут удалены без возможности восстановления.`,
                        )
                      )
                        return;
                      setBusy(true);
                      setError("");
                      try {
                        await api(
                          `/profiles/${encodeURIComponent(p.id)}/worlds/${encodeURIComponent(world.name)}`,
                          { method: "DELETE" },
                        );
                        const remaining = (worlds[p.id] || []).filter(
                          (w) => w.name !== world.name,
                        );
                        setSelectedWorlds((current) => ({
                          ...current,
                          [p.id]: selectWorld(
                            remaining,
                            current[p.id],
                            status?.profileId === p.id
                              ? status.world
                              : undefined,
                          ),
                        }));
                        await loadWorlds();
                      } catch (e) {
                        setError(errorMessage(e));
                      } finally {
                        setBusy(false);
                      }
                    }}
                  >
                    Удалить
                  </button>
                </div>
              ))}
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
