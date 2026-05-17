import { Link } from "react-router-dom";
import { PATHS } from "../routes/paths";

export function NotFoundPage() {
  return (
    <main className="min-h-screen bg-light text-ink">
      <div className="mx-auto flex max-w-4xl flex-col items-center px-6 py-24 text-center space-y-4">
        <p className="text-6xl font-semibold tracking-tight text-primary">404</p>
        <h1 className="text-3xl font-semibold tracking-tight">Page not found</h1>
        <p className="text-sm text-ink/70">
          The page you're looking for doesn't exist or may have moved.
        </p>
        <Link
          to={PATHS.home}
          className="mt-2 inline-block rounded bg-primary px-4 py-2 text-light hover:opacity-90"
        >
          Back to home
        </Link>
      </div>
    </main>
  );
}
