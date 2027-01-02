import { api } from "@/lib/api/client";
import { deviceOf } from "@/lib/device-route";

// 記下這一台剛剛練習過離線收銀。
export async function POST(request: Request) {
  const token = await deviceOf(request);
  if (typeof token !== "string") {
    return token;
  }
  try {
    const { response } = await api.POST("/device/offline-practice", { headers: { "Device-Token": token } });
    return new Response(null, { status: response.status });
  } catch {
    return new Response(null, { status: 502 });
  }
}
