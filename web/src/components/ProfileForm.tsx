import type { Dispatch, SetStateAction, FormEvent } from "react";
import type { Profile, Configuration, VersionCatalog } from "../types";
import VersionFields from "./VersionFields";
import ModsField from "./ModsField";
import { useState } from "react";

interface ProfileFormProps {
  selected: Profile | null;
  save: (event: FormEvent<HTMLFormElement>) => void;
  id: string;
  setId: Dispatch<SetStateAction<string>>;
  config: Configuration;
  setConfig: Dispatch<SetStateAction<Configuration>>;
  versions: VersionCatalog | null;
  versionsError: string;
  eula: boolean;
  setEula: Dispatch<SetStateAction<boolean>>;
  onCancel: () => void;
}

export default function ProfileForm({ selected, save, id, setId, config, setConfig, versions, versionsError, eula, setEula, onCancel }: ProfileFormProps) {
  const [uploading, setUploading] = useState(false);
  return (
    <section className="panel">
      <h2>{selected ? "Изменить профиль" : "Новый профиль"}</h2>
      <form onSubmit={save}>
        <label>
          ID профиля
          <input
            value={id}
            disabled={!!selected}
            onChange={(e) => setId(e.target.value)}
            required
          />
        </label>
        <VersionFields
          config={config}
          setConfig={setConfig}
          versions={versions}
          versionsError={versionsError}
        />
        <ModsField config={config} setConfig={setConfig} onUploadingChange={setUploading} />
        {([
          ["name", "Название"],
          ["image", "Docker-образ"],
          ["motd", "Описание сервера"],
        ] as const).map(([key, label]) => (
          <label key={key}>
            {label}
            <input
              required={key !== "motd"}
              value={config[key] || ""}
              onChange={(e) =>
                setConfig({ ...config, [key]: e.target.value })
              }
            />
          </label>
        ))}
        <label>
          Память, МБ
          <input
            type="number"
            min="512"
            max="262144"
            value={config.memoryMb}
            onChange={(e) =>
              setConfig({ ...config, memoryMb: Number(e.target.value) })
            }
            required
          />
        </label>
        <label>
          Максимум игроков
          <input
            type="number"
            min="1"
            max="1000"
            value={config.maxPlayers || 20}
            onChange={(e) =>
              setConfig({
                ...config,
                maxPlayers: Number(e.target.value),
              })
            }
            required
          />
        </label>
        <label>
          Режим
          <select
            value={config.gameMode || "survival"}
            onChange={(e) =>
              setConfig({ ...config, gameMode: e.target.value })
            }
          >
            {["survival", "creative", "adventure", "spectator"].map(
              (x) => (
                <option key={x}>{x}</option>
              ),
            )}
          </select>
        </label>
        <label>
          Сложность
          <select
            value={config.difficulty || "normal"}
            onChange={(e) =>
              setConfig({ ...config, difficulty: e.target.value })
            }
          >
            {["peaceful", "easy", "normal", "hard"].map((x) => (
              <option key={x}>{x}</option>
            ))}
          </select>
        </label>
        <label className="check">
          <input
            type="checkbox"
            checked={!!config.pvp}
            onChange={(e) =>
              setConfig({ ...config, pvp: e.target.checked })
            }
          />{" "}
          PvP
        </label>
        <label className="check">
          <input
            type="checkbox"
            checked={eula}
            onChange={(e) => setEula(e.target.checked)}
            required
          />{" "}
          Я принимаю{" "}
          <a
            href="https://www.minecraft.net/eula"
            target="_blank"
            rel="noreferrer"
          >
            Minecraft EULA
          </a>
        </label>
        <div>
          <button disabled={uploading}>Сохранить</button>{" "}
          <button
            type="button"
            className="secondary"
            onClick={onCancel}
          >
            Отмена
          </button>
        </div>
      </form>
    </section>
  );
}
