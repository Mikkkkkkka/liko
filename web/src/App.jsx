import React, { useEffect, useState } from "react";
import { api } from "./api";
import LoginPanel from "./components/LoginPanel";
import ProfilesPage from "./components/ProfilesPage";
import ProfileForm from "./components/ProfileForm";
import UsersPage from "./components/UsersPage";
import AuditPage from "./components/AuditPage";

const empty = {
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
  const [user, setUser] = useState(null),
    [setup, setSetup] = useState(false),
    [loading, setLoading] = useState(true);
  const [error, setError] = useState(""),
    [profiles, setProfiles] = useState([]),
    [selected, setSelected] = useState(null);
  const [config, setConfig] = useState(empty),
    [id, setId] = useState(""),
    [eula, setEula] = useState(false);
  const [username, setUsername] = useState(""),
    [password, setPassword] = useState(""),
    [role, setRole] = useState("player");
  const [users, setUsers] = useState([]),
    [audit, setAudit] = useState([]),
    [tab, setTab] = useState("profiles");
  const [versions, setVersions] = useState(null),
    [versionsError, setVersionsError] = useState("");
  const canEdit = user && user.role !== "player";
  useEffect(() => {
    if (canEdit)
      api("/versions")
        .then(setVersions)
        .catch((e) => setVersionsError(e.message));
  }, [canEdit]);
  async function refresh() {
    setProfiles(await api("/profiles"));
    if (user?.role === "admin") {
      setUsers(await api("/users"));
      setAudit(await api("/audit"));
    }
  }
  useEffect(() => {
    Promise.all([api("/setup"), api("/me").catch(() => null)])
      .then(([s, u]) => {
        setSetup(s.required);
        setUser(u);
      })
      .catch((e) => setError(e.message))
      .finally(() => setLoading(false));
  }, []);
  useEffect(() => {
    if (user) refresh().catch((e) => setError(e.message));
  }, [user]);
  async function run(fn) {
    setError("");
    try {
      await fn();
    } catch (e) {
      setError(e.message);
    }
  }
  function auth(e) {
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
        await api("/login", {
          method: "POST",
          body: JSON.stringify({ username, password }),
        }),
      );
      setPassword("");
    });
  }
  function edit(p) {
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
  function save(e) {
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
        <LoginPanel setup={setup} auth={auth} username={username} setUsername={setUsername} password={password} setPassword={setPassword} />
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
            <ProfilesPage user={user} profiles={profiles} canEdit={canEdit} edit={edit} onCreate={createProfile} />
          )}
          {tab === "edit" && canEdit && (
            <ProfileForm selected={selected} save={save} id={id} setId={setId} config={config} setConfig={setConfig} versions={versions} versionsError={versionsError} eula={eula} setEula={setEula} setTab={setTab} />
          )}
          {tab === "users" && user.role === "admin" && (
            <UsersPage users={users} user={user} run={run} refresh={refresh} setUser={setUser} username={username} setUsername={setUsername} password={password} setPassword={setPassword} role={role} setRole={setRole} />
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
