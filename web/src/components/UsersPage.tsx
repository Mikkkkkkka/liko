import type { Dispatch, SetStateAction } from "react";
import type { User, Role } from "../types";
import { api } from "../api";

interface UsersPageProps {
  users: User[];
  user: User;
  run: (fn: () => Promise<void>) => Promise<void>;
  refresh: () => Promise<void>;
  setUser: Dispatch<SetStateAction<User | null>>;
  username: string;
  setUsername: Dispatch<SetStateAction<string>>;
  password: string;
  setPassword: Dispatch<SetStateAction<string>>;
  role: Role;
  setRole: Dispatch<SetStateAction<Role>>;
}

export default function UsersPage({ users, user, run, refresh, setUser, username, setUsername, password, setPassword, role, setRole }: UsersPageProps) {
  return (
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
                if (u.id === user.id) setUser(await api<User>("/me"));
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
            minLength={3}
            maxLength={32}
            value={username}
            onChange={(e) => setUsername(e.target.value)}
          />
        </label>
        <label>
          Пароль
          <input
            type="password"
            required
            minLength={12}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </label>
        <label>
          Роль
          <select
            value={role}
            onChange={(e) => setRole(e.target.value as Role)}
          >
            <option value="player">Игрок</option>
            <option value="editor">Редактор</option>
            <option value="admin">Администратор</option>
          </select>
        </label>
        <button>Создать</button>
      </form>
    </section>
  );
}
