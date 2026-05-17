import { createBrowserRouter } from "react-router-dom";
import { AppsPage } from "../pages/AppsPage";
import { AppsReviewPage } from "../pages/AppsReviewPage";
import { ROUTE_PATTERNS } from "./paths";

export const router = createBrowserRouter([
  { path: ROUTE_PATTERNS.home,       element: <AppsPage /> },
  { path: ROUTE_PATTERNS.appReviews, element: <AppsReviewPage /> },
]);
