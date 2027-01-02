// 依網域決定要顯示哪一組頁面（ADR-0008）。
export type Site =
  | { kind: "marketing" } // takotable.xxx：產品首頁
  | { kind: "app" } // app.takotable.xxx：後台
  | { kind: "shop"; brand: string }; // {brand}.takotable.xxx：顧客頁面

export function siteOf(host: string, rootDomain: string): Site {
  const hostname = host.split(":")[0].toLowerCase();
  if (!hostname.endsWith(`.${rootDomain}`)) {
    return { kind: "marketing" };
  }
  const subdomain = hostname.slice(0, -rootDomain.length - 1);
  if (subdomain === "app") {
    return { kind: "app" };
  }
  if (subdomain === "www") {
    return { kind: "marketing" };
  }
  return { kind: "shop", brand: subdomain };
}

// 網址改寫成 app/[locale]/ 底下的內部路徑（語系由 next-intl 補在最前面）。
export function internalPath(site: Site, pathname: string): string {
  const rest = pathname === "/" ? "" : pathname;
  switch (site.kind) {
    case "marketing":
      return `/site${rest}`;
    case "app":
      return `/app${rest}`;
    case "shop":
      return `/shop/${site.brand}${rest}`;
  }
}
