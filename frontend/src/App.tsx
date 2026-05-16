import { useState } from "react";

export default function App() {
  const [status, setStatus] = useState<string>("");
  const [loading, setLoading] = useState(false);

  async function checkHealth() {
    setLoading(true);
    try {
      const res = await fetch("/api/health");
      const data = await res.json();
      setStatus(JSON.stringify(data));
    } catch (err) {
      setStatus(`error: ${(err as Error).message}`);
    } finally {
      setLoading(false);
    }
  }

  return (
    <div className="min-h-screen bg-slate-950 text-slate-100 flex items-center justify-center px-4">
      <div className="max-w-md w-full space-y-6">
        <header>
          <h1 className="text-3xl font-semibold tracking-tight">Runway</h1>
          <p className="text-slate-400 text-sm mt-1">
            Go + React/TS/Tailwind monorepo boilerplate.
          </p>
        </header>

        <button
          onClick={checkHealth}
          disabled={loading}
          className="px-4 py-2 rounded-md bg-indigo-500 hover:bg-indigo-400 disabled:opacity-50 transition font-medium"
        >
          {loading ? "Checking..." : "Check /api/health"}
        </button>

        {status && (
          <pre className="rounded-md bg-slate-900 border border-slate-800 p-3 text-sm overflow-x-auto">
            {status}
          </pre>
        )}
      </div>
    </div>
  );
}
