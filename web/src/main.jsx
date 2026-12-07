import React, { useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import "./style.css";

async function api(path, options = {}) {
  const res = await fetch("/api" + path, {
    ...options,
    headers: { "Content-Type": "application/json" },
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error || "Ошибка запроса");
  return body;
}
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
function VersionFields({ config, setConfig, versions, versionsError }) {
  const [manual, setManual] = useState(false);
  const minecraft = versions?.minecraft || [];
  const loaders = versions?.neoforge?.[config.minecraftVersion] || [];
  const changeMinecraft = (e) =>
    setConfig({
      ...config,
      minecraftVersion: e.target.value,
      loaderVersion: "",
    });
  const changeLoader = (e) =>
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
function ServerPanel({ user, profiles }) {
  const [status, setStatus] = useState(null),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    [logs, setLogs] = useState("");
  async function refresh() {
    try {
      setStatus(await api("/server"));
      setError("");
    } catch (e) {
      setError(e.message);
    }
  }
  useEffect(() => {
    refresh();
    const timer = setInterval(refresh, 10000);
    return () => clearInterval(timer);
  }, []);
  async function action(path, body) {
    setBusy(true);
    setError("");
    try {
      await api(path, { method: "POST", body: JSON.stringify(body || {}) });
      await refresh();
    } catch (e) {
      setError(e.message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="panel">
      <h2>Сервер</h2>
      {status && (
        <p>
          Состояние: {status.state}{" "}
          {status.profileId &&
            `· ${status.profileId}, редакция ${status.revision}`}
        </p>
      )}
      {error && <p className="error">{error}</p>}
      {user.role === "admin" && (
        <>
          <div className="user-row">
            <button disabled={busy} onClick={() => action("/server/stop")}>
              Остановить
            </button>
            <button
              className="secondary"
              disabled={busy}
              onClick={async () => {
                try {
                  setLogs((await api("/server/logs")).logs);
                } catch (e) {
                  setError(e.message);
                }
              }}
            >
              Показать логи
            </button>
          </div>
          {profiles.map((p) => (
            <div className="user-row" key={p.id}>
              <span>
                {p.configuration.name} · редакция {p.revision}
              </span>
              <button
                disabled={busy}
                onClick={() =>
                  action("/server/apply", { id: p.id, revision: p.revision })
                }
              >
                Запустить / применить
              </button>
            </div>
          ))}
          {busy && (
            <p>Выполняется операция. Это может занять несколько минут…</p>
          )}
          {logs && (
            <pre
              style={{
                whiteSpace: "pre-wrap",
                overflowWrap: "anywhere",
                maxHeight: 400,
                overflow: "auto",
              }}
            >
              {logs}
            </pre>
          )}
        </>
      )}
    </section>
  );
}
function App() {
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
        <section className="panel login">
          <p className="eyebrow">
            {setup ? "ПЕРВЫЙ ЗАПУСК" : "ДОБРО ПОЖАЛОВАТЬ"}
          </p>
          <h1>{setup ? "Создайте администратора" : "Вход в Liko"}</h1>
          <form onSubmit={auth}>
            <label>
              Логин
              <input
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                required
                minLength="3"
                maxLength="32"
              />
            </label>
            <label>
              Пароль
              <input
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
                minLength={setup ? 12 : undefined}
              />
            </label>
            {setup && <p>Пароль должен содержать не менее 12 символов.</p>}
            <button>{setup ? "Создать и войти" : "Войти"}</button>
          </form>
        </section>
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
            <section>
              <ServerPanel user={user} profiles={profiles} />
              <div className="section-title">
                <div>
                  <p className="eyebrow">КОНФИГУРАЦИИ</p>
                  <h1>Профили</h1>
                </div>
                {canEdit && (
                  <button
                    onClick={() => {
                      setSelected(null);
                      setId("");
                      setConfig({ ...empty });
                      setEula(false);
                      setTab("edit");
                    }}
                  >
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
          )}
          {tab === "edit" && canEdit && (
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
                {[
                  ["name", "Название"],
                  ["image", "Docker-образ"],
                  ["motd", "Описание сервера"],
                ].map(([key, label]) => (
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
          )}
          {tab === "users" && user.role === "admin" && (
            <section className="panel">
              <h2>Пользователи</h2>
              {users.map((u) => (
                <div className="user-row" key={u.id}>
                  <span>{u.username}</span>
                  <select
                    value={u.role}
                    onChange={(e) =>
                      run(async () => {
                        await api("/users/" + u.id + "/role", {
                          method: "PUT",
                          body: JSON.stringify({ role: e.target.value }),
                        });
                        await refresh();
                        if (u.id === user.id) setUser(await api("/me"));
                      })
                    }
                  >
                    <option value="player">Игрок</option>
                    <option value="editor">Редактор</option>
                    <option value="admin">Администратор</option>
                  </select>
                </div>
              ))}
              <h2>Новый пользователь</h2>
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  run(async () => {
                    await api("/users", {
                      method: "POST",
                      body: JSON.stringify({ username, password, role }),
                    });
                    setUsername("");
                    setPassword("");
                    await refresh();
                  });
                }}
              >
                <label>
                  Логин
                  <input
                    required
                    minLength="3"
                    maxLength="32"
                    value={username}
                    onChange={(e) => setUsername(e.target.value)}
                  />
                </label>
                <label>
                  Пароль
                  <input
                    type="password"
                    required
                    minLength="12"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                  />
                </label>
                <label>
                  Роль
                  <select
                    value={role}
                    onChange={(e) => setRole(e.target.value)}
                  >
                    <option value="player">Игрок</option>
                    <option value="editor">Редактор</option>
                    <option value="admin">Администратор</option>
                  </select>
                </label>
                <button>Создать</button>
              </form>
            </section>
          )}
          {tab === "audit" && user.role === "admin" && (
            <section className="panel">
              <h2>Журнал действий</h2>
              {audit.length ? (
                audit.map((a) => (
                  <p key={a.id}>
                    {a.createdAt} · {a.actor} · {a.action} · {a.target}
                  </p>
                ))
              ) : (
                <p>Записей пока нет.</p>
              )}
            </section>
          )}
        </>
      )}
      <footer>
        LIKO <span>Создано для совместной игры</span>
      </footer>
    </main>
  );
}
createRoot(document.getElementById("root")).render(<App />);
