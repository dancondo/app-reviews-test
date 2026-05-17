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

export function useAppBySlug(slug: string) {
  const [data, setData]       = useState<App | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError]     = useState<Error | null>(null);

  const fetchApp = useCallback(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    appsApi
      .getAppBySlug(slug)
      .then((a) => { if (!cancelled) setData(a); })
      .catch((e: Error) => { if (!cancelled) setError(e); })
      .finally(() => { if (!cancelled) setLoading(false); });
    return () => { cancelled = true; };
  }, [slug]);

  useEffect(() => {
    const cancel = fetchApp();
    return cancel;
  }, [fetchApp]);

  return { data, loading, error, refetch: fetchApp };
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
