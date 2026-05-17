# Frontend — App Store Reviews Viewer

A small Vite + React + TypeScript single-page app that renders recent iOS App Store reviews. Users register apps by their App Store ID, enqueue a polling job, watch its state stream in via Server-Sent Events, and read the resulting reviews — defaulting to the last 48 hours, with a dropdown to widen or narrow the window.

The app is intentionally lean: **three runtime dependencies** (React, React-DOM, React Router), no state library, no data-fetching library, no CSS-in-JS. Custom hooks wrap `fetch` and `EventSource`; Tailwind handles styling.

---

## Quickstart

From the repository root:

```sh
make install    # one-time
make frontend   # vite dev server on :5173
```

The dev server proxies `/api/*` to `http://localhost:8080` (overridable via `VITE_API_PROXY_TARGET`) with **no path rewrite** — the same `/api/...` paths work in dev, in Compose, and in production. The backend must be running (`make backend` or `make up`).

Run the test suite with `npm test` (watch) or `npm test -- --run` (one-shot) from `frontend/`.

---

## Stack

| Layer        | Choice                                                                                                  |
| ------------ | ------------------------------------------------------------------------------------------------------- |
| Framework    | React 18 with the new JSX transform.                                                                    |
| Language     | TypeScript 5, `strict: true`, `noUnusedLocals`, `noUnusedParameters`.                                   |
| Bundler      | Vite 5 (`@vitejs/plugin-react` for Fast Refresh).                                                       |
| Routing      | `react-router-dom` v7, `createBrowserRouter`.                                                           |
| Styling      | Tailwind CSS 3 with custom design tokens. `index.css` is three `@tailwind` directives.                  |
| HTTP         | Bare `fetch` wrapped in a 50-line `providers/api.ts`. Real-time updates use `EventSource` directly.     |
| State        | Local component state + custom hooks. No Redux / Zustand / Context.                                     |
| Testing      | Vitest + jsdom + `@testing-library/react`. Hooks tested via `renderHook`; `EventSource` mocked.         |

---

## Architecture at a glance

### Routes

| Path                       | Page                | Renders                                                                                  |
| -------------------------- | ------------------- | ---------------------------------------------------------------------------------------- |
| `/`                        | `AppsPage`          | Paginated list of apps, "+ New app" modal.                                               |
| `/apps/:slug/reviews`      | `AppsReviewPage`    | `AppInfo` header + `ReviewsJobBanner` (SSE) + `ReviewsList` (range selector, default 48h). |
| `*`                        | `NotFoundPage`      | 404 + link home.                                                                         |

Path constants live in `src/routes/paths.tsx` (`PATHS.home`, `PATHS.appReviews(slug)`) so navigation never hardcodes strings.

### Feature-folder layout

```
src/
├── main.tsx                          # React mount + StrictMode
├── App.tsx                           # <RouterProvider/>
├── routes/
│   ├── index.tsx                     # createBrowserRouter config
│   └── paths.tsx                     # PATHS + ROUTE_PATTERNS
├── providers/
│   └── api.ts                        # fetch wrapper, ApiError class
├── pages/
│   ├── AppsPage.tsx
│   ├── AppsReviewPage.tsx
│   └── NotFoundPage.tsx
├── features/
│   ├── apps/
│   │   ├── api.ts                    # listApps, createApp, getAppBySlug
│   │   ├── hooks.ts                  # useApps, useAppBySlug, useCreateApp
│   │   ├── hooks.test.ts             # vitest coverage for the three hooks above
│   │   ├── types.ts                  # App, Provider, ListAppsResponse, ...
│   │   └── components/
│   │       ├── AppList.tsx           # list + pagination + Create modal trigger
│   │       ├── AppInfo.tsx           # header for the reviews page
│   │       └── CreateAppModal.tsx
│   └── reviews/
│       ├── api.ts                    # listReviews, enqueueReviewJob
│       ├── hooks.ts                  # useReviews, useReviewsJobSummary (SSE), useEnqueueReviewJob
│       ├── hooks.test.ts             # vitest coverage incl. MockEventSource lifecycle
│       ├── types.ts                  # Review, IngestionJob, AppJobsSummary, ...
│       └── components/
│           ├── ReviewsList.tsx       # range dropdown + reload + list
│           └── ReviewsJobBanner.tsx  # SSE-driven status + Enqueue button
├── shared/components/
│   ├── Button.tsx                    # primary | ghost | outline; sm | md
│   ├── Modal.tsx                     # portal, backdrop, Esc-to-close
│   └── Pagination.tsx
├── test/
│   └── setup.ts                      # MockEventSource global for hook tests
└── index.css                         # @tailwind base; components; utilities;
```

Each feature folder owns its types, API client, hooks, and components, so reading one folder gives a complete picture of one feature.

---

## Data fetching

`providers/api.ts` exposes typed `get<T>`, `post<T>`, `patch<T>`, `put<T>`, `del<T>` over `fetch`. Non-2xx responses throw `ApiError` carrying `status` and a parsed `body`, so callers can branch on either.

Every read is a custom hook in `features/<domain>/hooks.ts` with the same surface:

```ts
function useReviews(params: ListReviewsParams) {
  // returns { data, loading, error, refetch }
}
```

The hook owns three concerns: the request lifecycle (`loading` → `data` | `error`), a `cancelled` flag in cleanup to prevent state updates on unmounted components, and a `refetch` callback. Mutations (`useCreateApp`, `useEnqueueReviewJob`) follow the same shape with `{ mutate, loading, error }`.

At three endpoints, this is fewer LOC than wiring `react-query`. At thirty endpoints, the calculus flips — `react-query` would buy retries, deduping, cache invalidation, and devtools. The boundary the codebase is *currently* on, and the one a future version would cross, is documented here on purpose.

---

## Real-time job status via SSE

`useReviewsJobSummary(slug)` opens an `EventSource` to `GET /api/apps/:slug/reviews/jobs`. Each backend `data:` frame is a serialized `AppJobsSummary`; the hook parses it and drops it into state. The `ReviewsJobBanner` component re-renders, flipping its message from "Scan queued" → "Scanning since …" → "Last scan completed at …" without polling.

```tsx
useEffect(() => {
  setData(null);
  setError(null);
  const es = new EventSource(`/api/apps/${slug}/reviews/jobs`);
  es.onmessage = (e) => setData(JSON.parse(e.data) as AppJobsSummary);
  es.onerror = () => setError(new Error("Lost connection to job stream"));
  return () => es.close();
}, [slug]);
```

Closing on unmount (or `slug` change) prevents leaked connections when the user navigates between apps. The backend complements this by only emitting frames when the payload byte-changes, so an idle stream is genuinely idle.

---

## UI walkthrough

### `/` — `AppsPage`

`AppList` fetches a page of apps (25/page) via `useApps`. Each row is a `<Link>` to that app's reviews page; the row shows the app name (truncated), its external ID, and a provider badge. The "+ New app" button opens `CreateAppModal`, which posts to `POST /api/apps` and on success closes the modal and refreshes the list.

### `/apps/:slug/reviews` — `AppsReviewPage`

Three stacked sections:

1. **`AppInfo`** — header with the app's name and `provider · externalId`.
2. **`ReviewsJobBanner`** — SSE-driven status. The "Enqueue scan" button is enabled only when the backend reports `status === "available-to-schedule"` or `"error"` (i.e. no job is queued or in flight). The banner copy switches on the status enum and renders the relevant timestamp via `toLocaleString()`.
3. **`ReviewsList`** — a range selector (`1h | 12h | 24h | 48h | 1w | 1m`, default `48h`) and a "Reload" button. Each review renders as a `ReviewCard`: title, author, version, formatted `reviewedAt`, and a `Score` star widget with an `aria-label` like `"4 out of 5"`. Empty / loading / error states each have their own copy.

### `*` — `NotFoundPage`

Centered 404 with a link back to `/`.

---

## Styling

Tailwind utility classes throughout, with custom tokens in `tailwind.config.js`:

| Token     | Hex       | Where it's used                                  |
| --------- | --------- | ------------------------------------------------ |
| `primary` | `#6a7fdb` | Buttons, provider badge, accents.                |
| `ink`     | `#1a1b1f` | Near-black text and foreground.                  |
| `light`   | `#f1f3fc` | App background.                                  |
| `error`   | `#c72525` | Error messages.                                  |
| `success` | `#6ec78b` | Defined; not yet used.                           |
| `warning` | `#ffad05` | Defined; not yet used.                           |

Opacity modifiers (`text-ink/60`, `border-ink/10`) carry the secondary-text and subtle-border roles, so the palette stays small. Light theme only.

---

## Type system

`features/apps/types.ts` and `features/reviews/types.ts` mirror the Go backend models 1:1 (`App`, `Review`, `IngestionJob`, `AppJobsSummary`, `JobsSummaryStatus`). Union types are preferred over enums (`type Provider = "apple" | "google"`). Strict mode catches drift the moment the backend changes a field shape, since the API responses are typed at the `get<T>` call site.

---

## Decisions, assumptions, and tradeoffs

### React Router for navigation

The app has two real screens (the apps list and the per-app reviews page) plus a 404. Even at that size, routing earns its keep: the per-app page needs a stable URL — `/apps/:slug/reviews` — so users can bookmark or share a specific app's reviews, browser back/forward works naturally, and the slug is consumed via `useParams()` at the boundary where the data fetch fires. Rolling that by hand with `window.location` and conditional rendering would reinvent path matching, history management, and `<Link>` semantics within the first hour of the app growing.

`react-router-dom` v7 is the obvious choice: it's the de-facto router in the React ecosystem, ships `createBrowserRouter` with a small surface area (`RouterProvider`, `Link`, `useParams`, `useNavigate`), and the v7 API is stable. The catch-all `*` route maps to `NotFoundPage` so deep links to defunct slugs land somewhere sensible. Path strings are centralized in `src/routes/paths.tsx` (`PATHS.home`, `PATHS.appReviews(slug)`) so renames are a one-file change.

The rest of the dependency choices are deliberately *absent*: no HTTP library (50 lines of `fetch` cover it; `EventSource` is native), no data-fetching library (five endpoints fit in custom hooks), no state library (no shared client state crosses screens). When the app grows past a handful of endpoints, the custom hooks will start to feel repetitive and that's the signal to adopt `react-query` — the boundary is documented here so the next contributor knows where it is.

### Feature folders over layer folders

Files for a feature live together (`features/reviews/{api,hooks,types,components}`) instead of being scattered across top-level `api/`, `hooks/`, `types/`, `components/` directories. The reviews feature is one folder; adding a third feature (e.g. notifications) means adding `features/notifications/`, not touching four directories. Shared primitives (`Button`, `Modal`, `Pagination`) live in `shared/components/`.

### SSE for real-time status

The backend has the data; SSE is the simplest way to push it. It needs no extra dep on either side (`EventSource` is built into every browser, `http.Flusher` is built into the Go stdlib), it survives reverse proxies that respect `X-Accel-Buffering: no`, and it auto-reconnects on transient drops. Websockets would be overkill — the channel is one-way.

### Tailwind over CSS-in-JS

Zero runtime, predictable bundle size, design tokens centralized in one file. The compromise is that long `className` strings can get noisy; the project sidesteps this by keeping components small.

### Light theme only, no dark mode

Out of scope for the challenge.

### Testing — what's covered, what isn't

**Hooks: 21 cases across the 6 data-fetching hooks** in `features/apps/hooks.ts` and `features/reviews/hooks.ts`. Each test file mocks its sibling `./api` module via `vi.mock` so assertions stay on hook behavior — loading transitions, error capture, refetch on param change, mutation re-throw — not on URL shapes. For the SSE hook, `src/test/setup.ts` installs a `MockEventSource` on `globalThis`, exposing the latest instance to tests so they can fire `onmessage` (valid JSON, malformed JSON), fire `onerror`, and assert `.close()` runs on both slug change and unmount. Co-located as `hooks.test.ts` next to each hook file; run with `npm test`.

Still on the backlog — chosen for the same risk-per-LOC reasoning, in order:

1. **`ReviewCard` + `Score`** — pure render. Assert title / author / version / formatted date / body render; star count matches `score`; `aria-label` reads `"N out of 5"`.
2. **`ReviewsList`** — integration-ish. Changing the range dropdown refires the fetch hook; empty / loading / error branches each render the expected copy.
3. **`providers/api.ts`** — `ApiError` carries `status` and parsed `body`; non-JSON error responses don't crash.

### What would land next

- Optimistic banner update when the user clicks "Enqueue scan" — currently the banner waits for the SSE round-trip before flipping to `job-scheduled`.
- A toast/notification primitive for create-app and enqueue-job success/failure.
- An app-level `ErrorBoundary` so a hook throwing doesn't take the whole UI down.
- URL-encoded range state so a 48 h view can be linked.
