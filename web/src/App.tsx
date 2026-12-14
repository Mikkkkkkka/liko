import { useEffect, useState } from "react";
import type { FormEvent } from "react";
import type {
  User,
  Profile,
  Configuration,
  VersionCatalog,
  AuditEntry,
  Role,
} from "./types";
import { api, errorMessage } from "./api";
import LoginPanel from "./components/LoginPanel";
import ProfilesPage from "./components/ProfilesPage";
import ProfileForm from "./components/ProfileForm";
import UsersPage from "./components/UsersPage";
import AuditPage from "./components/AuditPage";
import ModCleanup from "./components/ModCleanup";
import BackupsPanel from "./components/BackupsPanel";
import PrismImport from "./components/PrismImport";

type Tab = "profiles" | "edit" | "users" | "audit";

const empty: Configuration = {
  name: "",
  minecraftVersion: "1.21.1",
  loader: "neoforge",
  loaderVersion: "",
  image: "itzg/minecraft-server:java21",
  memoryMb: 4096,
  gameMode: "survival",
  difficulty: "normal",
  maxPlayers: 20,
  pvp: true,
  motd: "Minecraft Server",
  mods: [],
};
export default function App() {
  const [user, setUser] = useState<User | null>(null),
    [setup, setSetup] = useState(false),
    [loading, setLoading] = useState(true);
  const [error, setError] = useState(""),
    [profiles, setProfiles] = useState<Profile[]>([]),
    [selected, setSelected] = useState<Profile | null>(null);
  const [config, setConfig] = useState<Configuration>(empty),
    [id, setId] = useState(""),
    [eula, setEula] = useState(false);
  const [username, setUsername] = useState(""),
    [password, setPassword] = useState(""),
    [role, setRole] = useState<Role>("player");
  const [users, setUsers] = useState<User[]>([]),
    [audit, setAudit] = useState<AuditEntry[]>([]),
    [tab, setTab] = useState<Tab>("profiles");
  const [versions, setVersions] = useState<VersionCatalog | null>(null),
    [versionsError, setVersionsError] = useState("");
  const [deleting, setDeleting] = useState(false);
  const canEdit = !!user && user.role !== "player";
  useEffect(() => {
    if (canEdit)
      api<VersionCatalog>("/versions")
        .then(setVersions)
        .catch((e) => setVersionsError(errorMessage(e)));
  }, [canEdit]);
  async function refresh() {
    setProfiles(await api<Profile[]>("/profiles"));
    if (user?.role === "admin") {
      setUsers(await api<User[]>("/users"));
      setAudit(await api<AuditEntry[]>("/audit"));
    }
  }
  useEffect(() => {
    Promise.all([
      api<{ required: boolean }>("/setup"),
      api<User>("/me").catch(() => null),
    ])
      .then(([s, u]) => {
        setSetup(s.required);
        setUser(u);
      })
      .catch((e) => setError(errorMessage(e)))
      .finally(() => setLoading(false));
  }, []);
  useEffect(() => {
    if (user) refresh().catch((e) => setError(errorMessage(e)));
  }, [user]);
  async function run(fn: () => Promise<void>) {
    setError("");
    try {
      await fn();
    } catch (e) {
      setError(errorMessage(e));
    }
  }
  function auth(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    run(async () => {
      if (setup) {
        await api("/setup", {
          method: "POST",
          body: JSON.stringify({ username, password }),
        });
        setSetup(false);
      }
      setUser(
        await api<User>("/login", {
          method: "POST",
          body: JSON.stringify({ username, password }),
        }),
      );
      setPassword("");
    });
  }
  function edit(p: Profile) {
    setSelected(p);
    setId(p.id);
    setConfig({ ...p.configuration, mods: p.configuration.mods || [] });
    setEula(true);
    setTab("edit");
  }
  function createProfile() {
    setSelected(null);
    setId("");
    setConfig({ ...empty });
    setEula(false);
    setTab("edit");
  }
  async function deleteProfile(p: Profile) {
    setDeleting(true);
    setError("");
    try {
      const status = await api<{ state: string; profileId?: string }>(
        "/server",
      );
      if (status.profileId === p.id && status.state === "running") {
        window.alert(
          `Профиль «${p.configuration.name}» запущен. Останови сервер перед удалением.`,
        );
        return;
      }
      const confirmation = window.prompt(
        `Удалить профиль «${p.configuration.name}» и все его миры? Резервные копии сохранятся.\n\nДля подтверждения введи ID: ${p.id}`,
      );
      if (confirmation === null) return;
      if (confirmation !== p.id) {
        setError("ID профиля не совпадает. Удаление отменено.");
        return;
      }
      await api(`/profiles/${encodeURIComponent(p.id)}`, {
        method: "DELETE",
        body: JSON.stringify({ id: p.id, revision: p.revision }),
      });
      await refresh();
    } catch (e) {
      const message = errorMessage(e);
      if (message.includes("профиль запущен")) window.alert(message);
      else setError(message);
    } finally {
      setDeleting(false);
    }
  }
  function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    run(async () => {
      await api(
        selected ? "/profiles/" + encodeURIComponent(id) : "/profiles",
        {
          method: selected ? "PUT" : "POST",
          body: JSON.stringify({
            id,
            expectedRevision: selected?.revision || 0,
            eulaAccepted: eula,
            configuration: config,
          }),
        },
      );
      await refresh();
      setTab("profiles");
    });
  }
  return (
    <main>
      <header>
        <span className="brand">
          LIKO <small> / MINECRAFT SERVER</small>
        </span>
        {user && (
          <div>
            <span className="status">
              {user.username} · {user.role}
            </span>{" "}
            <button
              className="secondary"
              onClick={() =>
                run(async () => {
                  await api("/logout", { method: "POST" });
                  setUser(null);
                })
              }
            >
              Выйти
            </button>
          </div>
        )}
      </header>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      {loading ? (
        <p>Загрузка…</p>
      ) : !user ? (
        <LoginPanel
          setup={setup}
          auth={auth}
          username={username}
          setUsername={setUsername}
          password={password}
          setPassword={setPassword}
        />
      ) : (
        <>
          <nav>
            <button className="secondary" onClick={() => setTab("profiles")}>
              Профили
            </button>
            {user.role === "admin" && (
              <>
                <button className="secondary" onClick={() => setTab("users")}>
                  Пользователи
                </button>
                <button className="secondary" onClick={() => setTab("audit")}>
                  Журнал
                </button>
              </>
            )}
          </nav>
          {tab === "profiles" && (
            <>
              <ProfilesPage
                user={user}
                profiles={profiles}
                canEdit={canEdit}
                edit={edit}
                onCreate={createProfile}
                onDelete={deleteProfile}
                deleting={deleting}
              />
              {user.role === "admin" && (
                <>
                  <PrismImport refreshProfiles={refresh} />
                  <BackupsPanel profiles={profiles} refreshProfiles={refresh} />
                </>
              )}
            </>
          )}
          {tab === "edit" && canEdit && (
            <ProfileForm
              selected={selected}
              save={save}
              id={id}
              setId={setId}
              config={config}
              setConfig={setConfig}
              versions={versions}
              versionsError={versionsError}
              eula={eula}
              setEula={setEula}
              onCancel={() => setTab("profiles")}
            />
          )}
          {tab === "users" && user.role === "admin" && (
            <>
              <UsersPage
                users={users}
                user={user}
                run={run}
                refresh={refresh}
                setUser={setUser}
                username={username}
                setUsername={setUsername}
                password={password}
                setPassword={setPassword}
                role={role}
                setRole={setRole}
              />
              <ModCleanup />
            </>
          )}
          {tab === "audit" && user.role === "admin" && (
            <AuditPage audit={audit} />
          )}
        </>
      )}
      <footer>
        LIKO <span>Создано для совместной игры</span>
      </footer>
    </main>
  );
}
