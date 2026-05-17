import { AppList } from "../features/apps/components/AppList";

export function AppsPage() {
  return (
    <main className="min-h-screen bg-light text-ink">
      <div className="mx-auto max-w-4xl px-6 py-10 space-y-6">
        <header>
          <h1 className="text-3xl font-semibold tracking-tight">Apps</h1>
          <p className="mt-1 text-sm text-ink/70">
            Apps Runway is tracking. Add new ones to start ingesting reviews.
          </p>
        </header>
        <AppList />
      </div>
    </main>
  );
}
