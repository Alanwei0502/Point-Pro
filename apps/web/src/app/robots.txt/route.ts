import { env } from "@/lib/env";
import { siteOf } from "@/lib/hosts";

// 每個網域都有自己的 robots.txt。後台不收錄；顧客頁可以，含有憑證的頁面另外用 noindex 排除。
export function GET(request: Request) {
  const site = siteOf(request.headers.get("host") ?? "", env.rootDomain);
  const lines = ["User-agent: *", site.kind === "app" ? "Disallow: /" : "Allow: /"];
  if (site.kind === "marketing") {
    lines.push(`Sitemap: ${env.siteUrl}/sitemap.xml`);
  }
  return new Response(lines.join("\n") + "\n", { headers: { "Content-Type": "text/plain" } });
}
