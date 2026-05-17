export const PATHS = {
  home:       "/",
  appReviews: (slug: string) => `/apps/${slug}/reviews`,
} as const;

export const ROUTE_PATTERNS = {
  home:       "/",
  appReviews: "/apps/:slug/reviews",
  notFound:   "*",
} as const;
