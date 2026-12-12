import { useEffect, useState } from "react";
import { api, errorMessage } from "../api";
import type { Profile } from "../types";

interface Backup {
  id: string;
  profileId: string;
  createdAt: string;
  size: number;
}
interface Props {
  profiles: Profile[];
  refreshProfiles: () => Promise<void>;
}

export default function BackupsPanel({ profiles, refreshProfiles }: Props) {
  const [backups, setBackups] = useState<Backup[]>([]);
  const [profileID, setProfileID] = useState("");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  async function refresh() {
    setBackups(await api<Backup[]>("/backups"));
  }
  useEffect(() => {
    refresh().catch((e) => setMessage(errorMessage(e)));
  }, []);
  async function upload(file: File) {
    setBusy(true);
    setMessage("");
    try {
      const response = await fetch("/api/backups/upload", {
        method: "POST",
        headers: { "Content-Type": "application/zip" },
        body: file,
      });
      const result = await response.json();
      if (!response.ok)
        throw new Error(result.error || "Не удалось загрузить копию");
      await refresh();
      setMessage(
        `Копия профиля ${result.profileId} загружена. Теперь её можно восстановить.`,
      );
    } catch (e) {
      setMessage(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }
  async function create() {
    setBusy(true);
    setMessage("");
    try {
      await api("/backups", {
        method: "POST",
        body: JSON.stringify({ profileId: profileID }),
      });
      await refresh();
      setMessage("Резервная копия создана.");
    } catch (e) {
      setMessage(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }
  async function restore(b: Backup) {
    const id = window.prompt(
      `Новый ID профиля для копии «${b.profileId}» (существующий профиль не изменится):`,
      `${b.profileId}_copy`,
    );
    if (id === null) return;
    if (!/^[A-Za-z0-9][A-Za-z0-9._+\-]{0,63}$/.test(id)) {
      setMessage("Некорректный ID профиля.");
      return;
    }
    setBusy(true);
    setMessage("");
    try {
      await api(`/backups/${encodeURIComponent(b.id)}/restore`, {
        method: "POST",
        body: JSON.stringify({ profileId: id }),
      });
      await refreshProfiles();
      setMessage(
        `Профиль ${id} восстановлен. Запусти его, чтобы проверить мир.`,
      );
    } catch (e) {
      setMessage(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }
  async function remove(b: Backup) {
    if (!window.confirm(`Удалить резервную копию профиля «${b.profileId}» от ${new Date(b.createdAt).toLocaleString()}? Это действие нельзя отменить.`)) return;
    setBusy(true);
    setMessage("");
    try {
      await api(`/backups/${encodeURIComponent(b.id)}`, { method: "DELETE", body: JSON.stringify({ id: b.id }) });
      await refresh();
      setMessage("Резервная копия удалена.");
    } catch (e) {
      setMessage(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="panel">
      <h2>Резервные копии</h2>
      <p>
        Копии создаются вручную. Перед созданием или восстановлением останови
        сервер. Восстановление создаёт отдельный профиль.
      </p>
      <label>
        Профиль
        <select
          value={profileID}
          onChange={(e) => setProfileID(e.target.value)}
        >
          <option value="">Выбери профиль</option>
          {profiles.map((p) => (
            <option key={p.id} value={p.id}>
              {p.configuration.name}
            </option>
          ))}
        </select>
      </label>
      <button type="button" disabled={busy || !profileID} onClick={create}>
        Создать копию
      </button>
      <label>
        Загрузить резервную копию Liko
        <input
          type="file"
          accept=".zip,application/zip"
          disabled={busy}
          onChange={(e) => {
            const file = e.target.files?.[0];
            e.target.value = "";
            if (file) void upload(file);
          }}
        />
      </label>
      {busy && <p>Операция выполняется, это может занять время…</p>}
      {message && <p role="status">{message}</p>}
      {backups.length === 0 ? (
        <p>Резервных копий пока нет.</p>
      ) : (
        backups.map((b) => (
          <div className="user-row" key={b.id}>
            <span>
              {b.profileId} · {new Date(b.createdAt).toLocaleString()} ·{" "}
              {(b.size / 1048576).toFixed(1)} МиБ
            </span>
            <a href={`/api/backups/${encodeURIComponent(b.id)}`}>Скачать</a>
            <button
              type="button"
              className="secondary"
              disabled={busy}
              onClick={() => restore(b)}
            >
              Восстановить
            </button>
            <button type="button" className="secondary" disabled={busy} onClick={() => remove(b)}>
              Удалить
            </button>
          </div>
        ))
      )}
    </section>
  );
}
