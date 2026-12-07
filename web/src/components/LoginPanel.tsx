import type { FormHandler, Setter } from "../types";
export default function LoginPanel({ setup, auth, username, setUsername, password, setPassword }: { setup: boolean; auth: FormHandler; username: string; setUsername: Setter<string>; password: string; setPassword: Setter<string> }) {
  return (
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
            minLength={3}
            maxLength={32}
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
  );
}
