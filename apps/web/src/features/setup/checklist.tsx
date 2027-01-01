import { ChevronRight, Circle } from "lucide-react";
import { useTranslations } from "next-intl";

import { Link } from "@/components/link";
import type { components } from "@/lib/api/schema";

type Step = components["schemas"]["SetupStep"];

// 每一項去哪裡設定。menu 是整個品牌共用的菜單，其他都是這家門市的。
const pages: Record<Step, (brand: string, location: string) => string> = {
  menu: (brand) => `/${brand}/menu`,
  available_item: (brand, location) => `/${brand}/${location}/menu`,
  tables: (brand, location) => `/${brand}/${location}/floor-plan`,
  hours: (brand, location) => `/${brand}/${location}/settings`,
  pin: (brand, location) => `/${brand}/${location}/team`,
  device: (brand, location) => `/${brand}/${location}/team`,
  cash_float: (brand, location) => `/${brand}/${location}/settings`,
};

// 開始營業前還缺什麼。全部完成就不顯示；只是提醒，不擋任何操作。
export function SetupChecklist({ brand, location, missing }: { brand: string; location: string; missing: Step[] }) {
  const t = useTranslations("Setup");
  if (missing.length === 0) {
    return null;
  }
  return (
    <section aria-labelledby="setup" className="flex flex-col gap-3">
      <div>
        <h2 id="setup" className="text-lg font-semibold">
          {t("title", { count: missing.length })}
        </h2>
        <p className="text-sm text-muted-foreground">{t("hint")}</p>
      </div>
      <ul aria-labelledby="setup" className="divide-y rounded-lg border">
        {missing.map((step) => (
          <li key={step}>
            <Link
              href={pages[step](brand, location)}
              className="flex items-center gap-3 p-3 outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50"
            >
              <Circle aria-hidden className="size-4 shrink-0 text-muted-foreground" />
              <span className="mr-auto flex flex-col">
                <span className="font-medium">{t(`step.${step}`)}</span>
                <span className="text-sm text-muted-foreground">{t(`why.${step}`)}</span>
              </span>
              <ChevronRight aria-hidden className="size-4 shrink-0 text-muted-foreground" />
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}
