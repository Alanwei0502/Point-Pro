import { createNavigation } from "next-intl/navigation";

import { routing } from "./routing";

// 取代 next/link 與 next/navigation：會自動處理語系（例如切換語系時更新 cookie）。
export const { Link, redirect, usePathname, useRouter, getPathname } =
  createNavigation(routing);
