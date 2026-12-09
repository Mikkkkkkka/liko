import type { User, Profile } from "../types";
import ServerPanel from "./ServerPanel";

interface ProfilesPageProps {
  user: User;
  profiles: Profile[];
  canEdit: boolean;
  edit: (profile: Profile) => void;
  onCreate: () => void;
}

export default function ProfilesPage({ user, profiles, canEdit, edit, onCreate }: ProfilesPageProps) {
  return (
    <section>
      <ServerPanel user={user} profiles={profiles} />
      <div className="section-title">
        <div>
          <p className="eyebrow">КОНФИГУРАЦИИ</p>
          <h1>Профили</h1>
        </div>
        {canEdit && (
      <button onClick={onCreate}>
            + Создать профиль
          </button>
        )}
      </div>
      {profiles.length === 0 ? (
        <p>Профилей пока нет.</p>
      ) : (
        <div className="cards">
          {profiles.map((p) => (
            <article key={p.id}>
              <span>РЕДАКЦИЯ {p.revision}</span>
              <h2>{p.configuration.name}</h2>
              <p>
                Minecraft {p.configuration.minecraftVersion} · NeoForge{" "}
                {p.configuration.loaderVersion}
              </p>
              <p>
                {p.configuration.memoryMb} МБ · {p.configuration.image}
              </p>
              {(p.configuration.mods?.length ?? 0) > 0 && <details><summary>Моды ({p.configuration.mods.length})</summary><ul>{p.configuration.mods.map(mod => <li key={mod.fileName}>{mod.fileName} · {mod.side}</li>)}</ul></details>}
              {canEdit && (
                <button className="secondary" onClick={() => edit(p)}>
                  Редактировать
                </button>
              )}
            </article>
          ))}
        </div>
      )}
    </section>
  );
}
