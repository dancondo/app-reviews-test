import { useCallback, useEffect, useState } from "react";
import * as appsApi from "./api";
import type { App, CreateAppInput } from "./types";

export function useApps(params: appsApi.ListAppsParams) {
  const [data, setData]       = useState<App[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError]     = useState<Error | null>(null);

  const { limit, offset } = params;

  const fetchApps = useCallback(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    appsApi
      .listApps({ limit, offset })
      .then((r) => { if (!cancelled) setData(r.apps); })
      .catch((e: Error) => { if (!cancelled) setError(e); })
      .finally(() => { if (!cancelled) setLoading(false); });
    return () => { cancelled = true; };
  }, [limit, offset]);

  useEffect(() => {
    const cancel = fetchApps();
    return cancel;
  }, [fetchApps]);

  return { data, loading, error, refetch: fetchApps };
}

export function useCreateApp() {
  const [loading, setLoading] = useState(false);
  const [error, setError]     = useState<Error | null>(null);

  async function mutate(input: CreateAppInput): Promise<App> {
    setLoading(true);
    setError(null);
    try {
      return await appsApi.createApp(input);
    } catch (e) {
      setError(e as Error);
      throw e;
    } finally {
      setLoading(false);
    }
  }

  return { mutate, loading, error };
}
