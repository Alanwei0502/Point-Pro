import { redirect } from "next/navigation";
import type { NextRequest } from "next/server";

import { ApiError, unwrap } from "@/lib/api/result";
import { sessionApi } from "@/lib/auth/session";

export async function GET(request: NextRequest, { params }: RouteContext<"/[locale]/app/[brand]/export/file">) {
  const { brand } = await params;
  const api = await sessionApi();
  try {
    const zip = unwrap(
      await api.GET("/brands/{brand}/export", { params: { path: { brand } }, parseAs: "stream", signal: request.signal }),
    );
    const today = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Taipei" }).format(new Date());
    return new Response(zip, {
      headers: {
        "Content-Type": "application/zip",
        "Content-Disposition": `attachment; filename="${brand}-${today}.zip"`,
        "Cache-Control": "no-store",
      },
    });
  } catch (error) {
    if (!(error instanceof ApiError)) {
      throw error;
    }
    if (error.status === 401) {
      redirect("/auth/login");
    }
    redirect(`/${brand}/export?${new URLSearchParams({ error: error.code })}`);
  }
}
