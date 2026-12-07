import type { Dispatch, SetStateAction } from "react";
import type { Configuration, VersionCatalog } from "../types";
import type { ChangeEvent } from "react";
import { useState } from "react";

interface VersionFieldsProps {
  config: Configuration;
  setConfig: Dispatch<SetStateAction<Configuration>>;
  versions: VersionCatalog | null;
  versionsError: string;
}

export default function VersionFields({ config, setConfig, versions, versionsError }: VersionFieldsProps) {
  const [manual, setManual] = useState(false);
  const minecraft = versions?.minecraft || [];
  const loaders = versions?.neoforge?.[config.minecraftVersion] || [];
  const changeMinecraft = (e: ChangeEvent<HTMLInputElement | HTMLSelectElement>) =>
    setConfig({
      ...config,
      minecraftVersion: e.target.value,
      loaderVersion: "",
    });
  const changeLoader = (e: ChangeEvent<HTMLInputElement | HTMLSelectElement>) =>
    setConfig({ ...config, loaderVersion: e.target.value });
  return (
    <>
      <label className="check">
        <input
          type="checkbox"
          checked={manual}
          onChange={(e) => setManual(e.target.checked)}
        />{" "}
        Ввести конкретную версию
      </label>
      {manual ? (
        <>
          <label>
            Версия Minecraft
            <input
              list="minecraft-versions"
              required
              value={config.minecraftVersion}
              onChange={changeMinecraft}
            />
            <datalist id="minecraft-versions">
              {minecraft.map((v) => (
                <option key={v} value={v} />
              ))}
            </datalist>
          </label>
          <label>
            Версия NeoForge
            <input
              list="neoforge-versions"
              required
              value={config.loaderVersion}
              onChange={changeLoader}
            />
            <datalist id="neoforge-versions">
              {loaders.map((v) => (
                <option key={v} value={v} />
              ))}
            </datalist>
          </label>
        </>
      ) : (
        <>
          <label>
            Версия Minecraft
            <select
              required
              value={config.minecraftVersion}
              onChange={changeMinecraft}
            >
              <option value="">Выбери версию</option>
              {config.minecraftVersion &&
                !minecraft.includes(config.minecraftVersion) && (
                  <option value={config.minecraftVersion}>
                    {config.minecraftVersion} (нет в списке)
                  </option>
                )}
              {minecraft.map((v) => (
                <option key={v} value={v}>
                  {v}
                </option>
              ))}
            </select>
          </label>
          <label>
            Версия NeoForge
            <select
              required
              value={config.loaderVersion}
              onChange={changeLoader}
            >
              <option value="">Выбери версию</option>
              {config.loaderVersion &&
                !loaders.includes(config.loaderVersion) && (
                  <option value={config.loaderVersion}>
                    {config.loaderVersion} (нет в списке)
                  </option>
                )}
              {loaders.map((v) => (
                <option key={v} value={v}>
                  {v}
                </option>
              ))}
            </select>
          </label>
        </>
      )}
      <p>
        {versionsError ||
          (!versions
            ? "Загружаем список версий…"
            : !manual && loaders.length === 0
              ? "Для этой версии Minecraft сборки NeoForge не найдены."
              : "")}
      </p>
    </>
  );
}
