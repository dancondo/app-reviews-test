import { useParams } from "react-router-dom";

export function AppsReviewPage() {
  const { slug } = useParams<{ slug: string }>();
  return <div className="p-6 text-ink">AppsReviewPage stub — slug: {slug}</div>;
}
