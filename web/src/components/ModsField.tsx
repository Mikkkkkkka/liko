import { useState } from "react";
import type { Configuration, Mod } from "../types";
import type { Dispatch, SetStateAction } from "react";
import { errorMessage } from "../api";

export default function ModsField({ config, setConfig, onUploadingChange }: { config: Configuration; setConfig: Dispatch<SetStateAction<Configuration>>; onUploadingChange: (busy: boolean) => void }) {
  const [side, setSide] = useState<Mod["side"]>("both");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function upload(file: File) {
    setBusy(true); onUploadingChange(true); setError("");
    try {
      const query = new URLSearchParams({ name: file.name, side });
      const res = await fetch(`/api/mod-files?${query}`, { method: "POST", headers: { "Content-Type": "application/java-archive" }, body: file });
      const data = await res.json(); if (!res.ok) throw new Error(data.error || "Не удалось загрузить мод");
      const mod = data as Mod;
      setConfig(current => ({ ...current, mods: [...current.mods.filter(m => m.fileName.toLowerCase() !== mod.fileName.toLowerCase()), mod] }));
    } catch (e) { setError(errorMessage(e)); } finally { setBusy(false); onUploadingChange(false); }
  }
  return <fieldset><legend>Моды</legend><p>Изменения вступят в силу после сохранения профиля и применения редакции администратором.</p>
    {config.mods.map(mod => <div className="user-row" key={mod.fileName}><span>{mod.fileName}</span><select aria-label={`Назначение ${mod.fileName}`} value={mod.side} onChange={e => {const value=e.target.value as Mod["side"];setConfig(current => ({...current,mods:current.mods.map(m=>m.fileName===mod.fileName?{...m,side:value}:m)}))}}><option value="both">Клиент и сервер</option><option value="server">Только сервер</option><option value="client">Только клиент</option></select><button type="button" className="secondary" onClick={() => setConfig(current => ({...current, mods:current.mods.filter(m => m.fileName !== mod.fileName)}))}>Убрать</button></div>)}
    <label>Назначение<select value={side} onChange={e => setSide(e.target.value as Mod["side"])}><option value="both">Клиент и сервер</option><option value="server">Только сервер</option><option value="client">Только клиент</option></select></label>
    <label>Добавить файл .jar<input type="file" accept=".jar" disabled={busy} onChange={e => {const file=e.target.files?.[0];e.target.value="";if(file) void upload(file)}} /></label>
    {busy && <p>Загрузка… Дождись завершения перед сохранением.</p>}{error && <p className="error" role="alert">{error}</p>}
  </fieldset>
}
