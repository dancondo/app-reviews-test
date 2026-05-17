import { useState } from "react";
import { Link } from "react-router-dom";
import { PATHS } from "../../../routes/paths";
import { Button } from "../../../shared/components/Button";
import { Pagination } from "../../../shared/components/Pagination";
import { useApps } from "../hooks";
import type { App } from "../types";
import { CreateAppModal } from "./CreateAppModal";

const PAGE_SIZE = 25;

export function AppList() {
  const [page, setPage]               = useState(0);
  const [modalOpen, setModalOpen]     = useState(false);
  const { data, loading, error, refetch } = useApps({
    limit:  PAGE_SIZE,
    offset: page * PAGE_SIZE,
  });

  return (
    <section className="space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="text-xl font-semibold text-ink">All apps</h2>
        <Button size="sm" onClick={() => setModalOpen(true)}>
          + New app
        </Button>
      </div>

      {error && (
        <p className="rounded border border-error/40 bg-error/10 px-3 py-2 text-sm text-error">
          Failed to load apps: {error.message}
        </p>
      )}

      {loading && data.length === 0 && (
        <p className="text-sm text-ink/60">Loading apps…</p>
      )}

      {!loading && !error && data.length === 0 && (
        <p className="rounded border border-ink/10 bg-white px-3 py-6 text-center text-sm text-ink/60">
          No apps yet. Click "+ New app" to add the first one.
        </p>
      )}

      {data.length > 0 && (
        <ul className="divide-y divide-ink/10 rounded border border-ink/10 bg-white">
          {data.map((app) => (
            <li key={app.slug}>
              <AppRow app={app} />
            </li>
          ))}
        </ul>
      )}

      <Pagination
        page={page}
        pageSize={PAGE_SIZE}
        hasNextPage={data.length === PAGE_SIZE}
        onPageChange={setPage}
      />

      <CreateAppModal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        onCreated={() => {
          setPage(0);
          refetch();
        }}
      />
    </section>
  );
}

function AppRow({ app }: { app: App }) {
  return (
    <Link
      to={PATHS.appReviews(app.slug)}
      className="flex items-center justify-between gap-4 px-4 py-3 hover:bg-light"
    >
      <div className="min-w-0">
        <p className="truncate font-medium text-ink">{app.name}</p>
        <p className="truncate text-xs text-ink/60">{app.externalId}</p>
      </div>
      <span className="rounded-full bg-primary/10 px-2 py-0.5 text-xs font-medium text-primary">
        {app.provider}
      </span>
    </Link>
  );
}
