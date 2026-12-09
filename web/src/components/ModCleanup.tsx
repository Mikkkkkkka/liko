import { useState } from "react";
import { api, errorMessage } from "../api";

interface Candidate { hash: string; size: number }
interface CleanupResult { count: number; bytes: number }

export default function ModCleanup() {
  const [files, setFiles] = useState<Candidate[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const size = files?.reduce((sum, file) => sum + file.size, 0) ?? 0;
  async function preview() {
    setBusy(true); setMessage("");
    try { setFiles(await api<Candidate[]>("/mod-files/cleanup")); }
    catch (error) { setMessage(errorMessage(error)); }
    finally { setBusy(false); }
  }
  async function clean() {
    if (!files?.length || !window.confirm(`Удалить ${files.length} неиспользуемых архивов? Восстановить их будет нельзя.`)) return;
    setBusy(true); setMessage("");
    try {
      const result = await api<CleanupResult>("/mod-files/cleanup", { method: "POST", body: JSON.stringify({ hashes: files.map(file => file.hash) }) });
      setFiles(null); setMessage(`Удалено файлов: ${result.count}, освобождено ${(result.bytes / 1048576).toFixed(2)} МиБ.`);
    } catch (error) { setFiles(null); setMessage(errorMessage(error)); }
    finally { setBusy(false); }
  }
  return <section className="panel"><h2>Очистка файлов модов</h2>
    <p>Проверяются все сохранённые редакции. Загрузки за последние 24 часа не удаляются; перед очисткой сохрани изменения в открытых профилях.</p>
    <button type="button" className="secondary" disabled={busy} onClick={preview}>Проверить хранилище</button>
    {files && <p>Можно удалить: {files.length} файлов, {(size / 1048576).toFixed(2)} МиБ.</p>}
    {!!files?.length && <button type="button" disabled={busy} onClick={clean}>Удалить найденные файлы</button>}
    {message && <p role="status">{message}</p>}
  </section>;
}
