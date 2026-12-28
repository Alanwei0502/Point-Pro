import { cookies } from "next/headers";

import { expired, relayEvents } from "@/lib/api/live";
import { OPERATOR_COOKIE } from "@/lib/auth/cookies";
import { getDevice } from "@/lib/pos";

// 門市裝置的即時更新。
export async function GET(request: Request) {
  const token = (await cookies()).get(OPERATOR_COOKIE)?.value;
  const device = await getDevice();
  if (!token || !device) {
    return expired();
  }
  return relayEvents(request, device.brand.slug, device.location.slug, { "Operator-Token": token });
}
