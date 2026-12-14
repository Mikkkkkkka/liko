import { useState } from "react";
import { errorMessage } from "../api";

interface Preview {
  minecraftVersion: string;
  loaderVersion: string;
  mods: string[];
  worlds: { original: string; name: string }[];
  warnings: string[];
  checksum: string;
}
interface Props {
  refreshProfiles: () => Promise<void>;
}

export default function PrismImport({ refreshProfiles }: Props) {
  const [file, setFile] = useState<File | null>(null);
  const [preview, setPreview] = useState<Preview | null>(null);
  const [sides, setSides] = useState<Record<string, string>>({});
  const [id, setId] = useState("");
  const [name, setName] = useState("");
  const [eula, setEula] = useState(false);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");

  async function send(path: string, selected: File, options?: object) {
    const form = new FormData();
    if (options) form.append("options", JSON.stringify(options));
    form.append("archive", selected);
    const response = await fetch(`/api/prism/${path}`, {
      method: "POST",
      body: form,
    });
    const result = await response.json();
    if (!response.ok) throw new Error(result.error || "Ошибка импорта");
    return result;
  }
  async function inspect(selected: File) {
    setFile(null);
    setPreview(null);
    setSides({});
    setMessage("");
    setBusy(true);
    try {
      const result = (await send("preview", selected)) as Preview;
      setFile(selected);
      setPreview(result);
    } catch (e) {
      setMessage(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }
  async function importProfile() {
    if (!file || !preview) return;
    setBusy(true);
    setMessage("");
    try {
      await send("import", file, {
        id,
        name,
        sides,
        checksum: preview.checksum,
        eulaAccepted: eula,
      });
      setFile(null);
      setPreview(null);
      setSides({});
      setId("");
      setName("");
      setEula(false);
      await refreshProfiles();
      setMessage(
        `Профиль ${id} импортирован. Запусти его и проверь миры и моды.`,
      );
    } catch (e) {
      setMessage(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="panel">
      <h2>Импорт из Prism Launcher</h2>
      <p>
        Выбери ZIP, экспортированный Prism в формате экземпляра, с включёнными
        мирами и модами. Перед импортом останови сервер.
      </p>
      <label>
        Архив Prism
        <input
          type="file"
          accept=".zip,application/zip"
          disabled={busy}
          onChange={(e) => {
            const selected = e.target.files?.[0];
            e.target.value = "";
            if (selected) void inspect(selected);
          }}
        />
      </label>
      {busy && <p>Обрабатываю архив, это может занять время…</p>}
      {message && <p role="status">{message}</p>}
      {preview && (
        <>
          <p>
            Minecraft {preview.minecraftVersion} · NeoForge{" "}
            {preview.loaderVersion}
          </p>
          <label>
            ID нового профиля
            <input
              value={id}
              onChange={(e) => setId(e.target.value)}
              placeholder="my-profile"
              disabled={busy}
            />
          </label>
          <label>
            Название профиля
            <input
              value={name}
              onChange={(e) => setName(e.target.value)}
              disabled={busy}
            />
          </label>
          <h3>Миры ({preview.worlds.length})</h3>
          {preview.worlds.length ? (
            <ul>
              {preview.worlds.map((w) => (
                <li key={w.original}>
                  {w.original}
                  {w.original !== w.name && ` → ${w.name}`}
                </li>
              ))}
            </ul>
          ) : (
            <p>Миры не найдены; будет создан пустой мир world.</p>
          )}
          <p>
            Данные одиночного игрока, включая инвентарь, могут потребовать
            отдельного переноса в многопользовательский мир.
          </p>
          <h3>Моды ({preview.mods.length})</h3>
          <p>
            Выбери назначение каждого мода. Клиентские моды не попадут на
            сервер; совместимость и зависимости проверь отдельно.
          </p>
          {preview.mods.map((mod) => (
            <label key={mod}>
              {mod}
              <select
                value={sides[mod] || ""}
                disabled={busy}
                onChange={(e) => setSides({ ...sides, [mod]: e.target.value })}
              >
                <option value="">Выбери назначение</option>
                <option value="both">Клиент и сервер</option>
                <option value="client">Только клиент</option>
                <option value="server">Только сервер</option>
              </select>
            </label>
          ))}
          {preview.warnings.map((w) => (
            <p key={w}>{w}</p>
          ))}
          <p>
            Будут перенесены миры и папки config и defaultconfigs. Остальные
            файлы экземпляра не импортируются.
          </p>
          <p>
            Экспорт Liko для игроков пока не включает конфигурации и
            дополнительные файлы сборки.
          </p>
          <label className="check">
            <input
              type="checkbox"
              checked={eula}
              disabled={busy}
              onChange={(e) => setEula(e.target.checked)}
            />{" "}
            Принимаю{" "}
            <a
              href="https://www.minecraft.net/eula"
              target="_blank"
              rel="noreferrer"
            >
              Minecraft EULA
            </a>
          </label>
          <button
            type="button"
            disabled={
              busy ||
              !id ||
              !name ||
              !eula ||
              preview.mods.some((mod) => !sides[mod])
            }
            onClick={() => void importProfile()}
          >
            Импортировать профиль
          </button>
        </>
      )}
    </section>
  );
}
