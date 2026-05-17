import { renderHook, waitFor, act } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";

import * as appsApi from "./api";
import { useApps, useAppBySlug, useCreateApp } from "./hooks";
import type { App, CreateAppInput } from "./types";

vi.mock("./api");

const fakeApp = (overrides: Partial<App> = {}): App => ({
  slug:       "test-app",
  name:       "Test App",
  provider:   "apple",
  externalId: "12345",
  ...overrides,
});

function deferred<T>(): {
  promise: Promise<T>;
  resolve: (value: T) => void;
  reject:  (reason: unknown) => void;
} {
  let resolve!: (value: T) => void;
  let reject!:  (reason: unknown) => void;
  const promise = new Promise<T>((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
}

beforeEach(() => {
  vi.resetAllMocks();
});

describe("useApps", () => {
  it("starts loading and populates data on resolve", async () => {
    const app = fakeApp();
    vi.mocked(appsApi.listApps).mockResolvedValue({ apps: [app] });

    const { result } = renderHook(() => useApps({ limit: 10, offset: 0 }));

    expect(result.current.loading).toBe(true);
    expect(result.current.data).toEqual([]);
    expect(result.current.error).toBeNull();

    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.data).toEqual([app]);
    expect(result.current.error).toBeNull();
    expect(appsApi.listApps).toHaveBeenCalledWith({ limit: 10, offset: 0 });
  });

  it("captures error and clears loading on reject", async () => {
    const boom = new Error("boom");
    vi.mocked(appsApi.listApps).mockRejectedValue(boom);

    const { result } = renderHook(() => useApps({ limit: 10, offset: 0 }));

    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.error).toBe(boom);
    expect(result.current.data).toEqual([]);
  });

  it("refetches when params change", async () => {
    const first  = fakeApp({ slug: "first"  });
    const second = fakeApp({ slug: "second" });
    vi.mocked(appsApi.listApps)
      .mockResolvedValueOnce({ apps: [first]  })
      .mockResolvedValueOnce({ apps: [second] });

    const { result, rerender } = renderHook(
      ({ limit, offset }) => useApps({ limit, offset }),
      { initialProps: { limit: 10, offset: 0 } },
    );

    await waitFor(() => expect(result.current.data).toEqual([first]));

    rerender({ limit: 20, offset: 10 });
    await waitFor(() => expect(result.current.data).toEqual([second]));
    expect(appsApi.listApps).toHaveBeenCalledTimes(2);
    expect(appsApi.listApps).toHaveBeenLastCalledWith({ limit: 20, offset: 10 });
  });

  it("exposes a working refetch", async () => {
    const a = fakeApp({ slug: "a" });
    const b = fakeApp({ slug: "b" });
    vi.mocked(appsApi.listApps)
      .mockResolvedValueOnce({ apps: [a] })
      .mockResolvedValueOnce({ apps: [b] });

    const { result } = renderHook(() => useApps({ limit: 10, offset: 0 }));
    await waitFor(() => expect(result.current.data).toEqual([a]));

    act(() => { result.current.refetch(); });
    await waitFor(() => expect(result.current.data).toEqual([b]));
  });

  it("ignores a stale in-flight response after params change", async () => {
    const first  = deferred<{ apps: App[] }>();
    const second = deferred<{ apps: App[] }>();
    vi.mocked(appsApi.listApps)
      .mockReturnValueOnce(first.promise)
      .mockReturnValueOnce(second.promise);

    const { result, rerender } = renderHook(
      ({ limit }) => useApps({ limit, offset: 0 }),
      { initialProps: { limit: 10 } },
    );

    rerender({ limit: 20 });

    const fresh = fakeApp({ slug: "fresh" });
    await act(async () => {
      second.resolve({ apps: [fresh] });
      await second.promise;
    });
    expect(result.current.data).toEqual([fresh]);

    const stale = fakeApp({ slug: "stale" });
    await act(async () => {
      first.resolve({ apps: [stale] });
      await first.promise;
    });
    expect(result.current.data).toEqual([fresh]);
  });
});

describe("useAppBySlug", () => {
  it("starts loading and populates data on resolve", async () => {
    const app = fakeApp({ slug: "alpha" });
    vi.mocked(appsApi.getAppBySlug).mockResolvedValue(app);

    const { result } = renderHook(() => useAppBySlug("alpha"));

    expect(result.current.loading).toBe(true);
    expect(result.current.data).toBeNull();

    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.data).toEqual(app);
    expect(appsApi.getAppBySlug).toHaveBeenCalledWith("alpha");
  });

  it("captures error on reject", async () => {
    const boom = new Error("nope");
    vi.mocked(appsApi.getAppBySlug).mockRejectedValue(boom);

    const { result } = renderHook(() => useAppBySlug("missing"));

    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.error).toBe(boom);
    expect(result.current.data).toBeNull();
  });

  it("refetches when slug changes", async () => {
    const a = fakeApp({ slug: "a" });
    const b = fakeApp({ slug: "b" });
    vi.mocked(appsApi.getAppBySlug)
      .mockResolvedValueOnce(a)
      .mockResolvedValueOnce(b);

    const { result, rerender } = renderHook(({ slug }) => useAppBySlug(slug), {
      initialProps: { slug: "a" },
    });
    await waitFor(() => expect(result.current.data).toEqual(a));

    rerender({ slug: "b" });
    await waitFor(() => expect(result.current.data).toEqual(b));
    expect(appsApi.getAppBySlug).toHaveBeenCalledTimes(2);
    expect(appsApi.getAppBySlug).toHaveBeenLastCalledWith("b");
  });
});

describe("useCreateApp", () => {
  const input: CreateAppInput = {
    name:       "New App",
    externalId: "999",
    provider:   "apple",
  };

  it("returns the created app and clears loading on success", async () => {
    const created = fakeApp({ slug: "new-app" });
    vi.mocked(appsApi.createApp).mockResolvedValue(created);

    const { result } = renderHook(() => useCreateApp());
    expect(result.current.loading).toBe(false);

    let returned: App | undefined;
    await act(async () => {
      returned = await result.current.mutate(input);
    });

    expect(returned).toEqual(created);
    expect(result.current.loading).toBe(false);
    expect(result.current.error).toBeNull();
    expect(appsApi.createApp).toHaveBeenCalledWith(input);
  });

  it("re-throws and sets error on failure", async () => {
    const boom = new Error("conflict");
    vi.mocked(appsApi.createApp).mockRejectedValue(boom);

    const { result } = renderHook(() => useCreateApp());

    let caught: unknown;
    await act(async () => {
      try {
        await result.current.mutate(input);
      } catch (e) {
        caught = e;
      }
    });

    expect(caught).toBe(boom);
    expect(result.current.error).toBe(boom);
    expect(result.current.loading).toBe(false);
  });
});
