import type { AuditEntry } from "../types";
export default function AuditPage({ audit }: { audit: AuditEntry[] }) {
  return (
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
  );
}
