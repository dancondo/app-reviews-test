import { useAppBySlug } from "../hooks";

interface AppInfoProps {
  slug: string;
}

export function AppInfo({ slug }: AppInfoProps) {
  const { data, loading, error } = useAppBySlug(slug);

  if (error) {
    return (
      <p className="rounded border border-error/40 bg-error/10 px-3 py-2 text-sm text-error">
        Failed to load app: {error.message}
      </p>
    );
  }

  if (loading && data == null) {
    return <p className="text-sm text-ink/60">Loading app…</p>;
  }

  if (data == null) return null;

  return (
    <header className="space-y-1">
      <h1 className="text-3xl font-semibold tracking-tight text-ink">
        {data.name}
      </h1>
      <p className="text-sm text-ink/60">
        {data.provider} · {data.externalId}
      </p>
    </header>
  );
}
