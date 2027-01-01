import { redirect } from "next/navigation";
import type { NextRequest } from "next/server";

import { ApiError, unwrap } from "@/lib/api/result";
import { sessionApi } from "@/lib/auth/session";

// 下載帳單明細。表單直接送到這裡，瀏覽器收到檔案時會留在原本的頁面。
export async function GET(request: NextRequest, { params }: RouteContext<"/[locale]/app/[brand]/[location]/sales/export">) {
  const { brand, location } = await params;
  const from = request.nextUrl.searchParams.get("from") ?? "";
  const until = request.nextUrl.searchParams.get("until") ?? "";
  const api = await sessionApi();
  try {
    const csv = unwrap(
      await api.GET("/brands/{brand}/locations/{location}/sales/export", {
        params: { path: { brand, location }, query: { from, until } },
        parseAs: "stream",
      }),
    );
    return new Response(csv, {
      headers: {
        "Content-Type": "text/csv; charset=utf-8",
        "Content-Disposition": `attachment; filename="${brand}-${location}-${from}-${until}.csv"`,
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
    // 回到原本的頁面說明原因，並保留選好的日期。
    redirect(`/${brand}/${location}?${new URLSearchParams({ from, until, exportError: error.code })}#export`);
  }
}
