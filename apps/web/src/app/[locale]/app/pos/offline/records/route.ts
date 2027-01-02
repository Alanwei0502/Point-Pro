import { api } from "@/lib/api/client";
import type { components } from "@/lib/api/schema";
import { deviceOf } from "@/lib/device-route";

// 轉送離線收銀機補傳的紀錄。內容由 API 依契約檢查。
export async function POST(request: Request) {
  const token = await deviceOf(request);
  if (typeof token !== "string") {
    return token;
  }
  const body = (await request.json().catch(() => undefined)) as components["schemas"]["OfflineRecordInput"] | undefined;
  if (!body) {
    return Response.json({ code: "invalid_request" }, { status: 400 });
  }
  try {
    const { data, error, response } = await api.POST("/device/offline-records", { headers: { "Device-Token": token }, body });
    return Response.json(data ?? error, { status: response.status });
  } catch {
    return Response.json({ code: "internal" }, { status: 502 });
  }
}
