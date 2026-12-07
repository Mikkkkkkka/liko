import type { Profile, FormHandler, Setter, Configuration, VersionCatalog, Tab } from "../types";
import VersionFields from "./VersionFields";

export default function ProfileForm({ selected, save, id, setId, config, setConfig, versions, versionsError, eula, setEula, setTab }: { selected: Profile | null; save: FormHandler; id: string; setId: Setter<string>; config: Configuration; setConfig: Setter<Configuration>; versions: VersionCatalog | null; versionsError: string; eula: boolean; setEula: Setter<boolean>; setTab: Setter<Tab> }) {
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
          <button>Сохранить</button>{" "}
          <button
            type="button"
            className="secondary"
            onClick={() => setTab("profiles")}
          >
            Отмена
          </button>
        </div>
      </form>
    </section>
  );
}
