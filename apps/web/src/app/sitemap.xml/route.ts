import { env } from "@/lib/env";
import { siteOf } from "@/lib/hosts";
import { marketingUrls } from "@/lib/marketing";

// 告訴搜尋引擎首頁有哪些語系。放在這裡而不是首頁的 <link>：
// hreflang 需要完整網址，首頁在建置時就產生，那時還不知道網域。
export function GET(request: Request) {
  if (siteOf(request.headers.get("host") ?? "", env.rootDomain).kind !== "marketing") {
    return new Response(null, { status: 404 });
  }
  const urls = marketingUrls(env.siteUrl);
  const links = urls.map((u) => `<xhtml:link rel="alternate" hreflang="${u.locale}" href="${u.url}"/>`).join("");
  const body = urls.map((u) => `<url><loc>${u.url}</loc>${links}</url>`).join("");
  return new Response(
    `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">${body}</urlset>
`,
    { headers: { "Content-Type": "application/xml" } },
  );
}
