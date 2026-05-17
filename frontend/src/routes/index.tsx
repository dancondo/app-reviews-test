import { createBrowserRouter } from "react-router-dom";
import { AppsPage } from "../pages/AppsPage";
import { AppsReviewPage } from "../pages/AppsReviewPage";
import { NotFoundPage } from "../pages/NotFoundPage";
import { ROUTE_PATTERNS } from "./paths";

export const router = createBrowserRouter([
  { path: ROUTE_PATTERNS.home,       element: <AppsPage /> },
  { path: ROUTE_PATTERNS.appReviews, element: <AppsReviewPage /> },
  { path: ROUTE_PATTERNS.notFound,   element: <NotFoundPage /> },
]);
