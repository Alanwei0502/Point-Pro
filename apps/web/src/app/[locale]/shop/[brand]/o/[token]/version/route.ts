import { guestApi } from "@/lib/api/guest";
import { ApiError, unwrap } from "@/lib/api/result";
import { pageVersion } from "@/lib/page-version";

// 點餐頁目前的版本。顧客的手機定時查詢，和頁面上的不同才重新讀取，不用每次都產生整頁。
export async function GET(_: Request, { params }: RouteContext<"/[locale]/shop/[brand]/o/[token]/version">) {
  const { token } = await params;
  try {
    const visit = unwrap(await (await guestApi()).POST("/visits/lookup", { body: { token } }));
    return answer(pageVersion(visit.version));
  } catch (error) {
    // 品牌停用、連結失效：回傳不可能相同的版本，讓頁面重新讀取並說明原因。
    // 查詢太頻繁（429）不是頁面有變，下次再查。
    if (error instanceof ApiError && error.status < 500 && error.status !== 429) {
      return answer("");
    }
    return new Response(null, { status: 502 });
  }
}

const answer = (version: string) => new Response(version, { headers: { "Cache-Control": "no-store" } });
