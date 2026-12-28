import { cookies } from "next/headers";

import { expired, relayEvents } from "@/lib/api/live";
import { ACCESS_COOKIE } from "@/lib/auth/cookies";

// 後台門市頁面的即時更新。
export async function GET(
  request: Request,
  { params }: RouteContext<"/[locale]/app/[brand]/[location]/live">,
) {
  const { brand, location } = await params;
  const token = (await cookies()).get(ACCESS_COOKIE)?.value;
  return token ? relayEvents(request, brand, location, { Authorization: `Bearer ${token}` }) : expired();
}
