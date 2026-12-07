import { useLocation, useNavigate } from "react-router";
import type { Entry } from "@/lib/routes";

// Goes back in history when the app pushed this page, so Back and Forward stay in step. Otherwise, e.g. the page was
// opened from a link or refreshed, goes to fallback instead of leaving the site.
export function useBack() {
  const navigate = useNavigate();
  const entry = useLocation().state as Entry | null;
  return (fallback: string) => (entry?.pushed ? navigate(-1) : navigate(fallback));
}
