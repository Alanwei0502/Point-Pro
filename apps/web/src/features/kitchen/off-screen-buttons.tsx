import { ArrowLeft, ArrowRight } from "lucide-react";
import { useTranslations } from "next-intl";

import { Button } from "@/components/ui/button";

import type { useOffScreen } from "./use-off-screen";

const style = "h-12 px-3 text-lg font-semibold tabular-nums";

// 沒有出現在畫面上的訂單一定要寫出來，才不會漏掉。
export function OffScreenButtons({ before, after, turn }: ReturnType<typeof useOffScreen>) {
  const t = useTranslations("Kitchen");
  return (
    <>
      {before > 0 && (
        <Button className={style} aria-label={t("moreBefore", { count: before })} onClick={() => turn(-1)}>
          <ArrowLeft aria-hidden />
          {t("before", { count: before })}
        </Button>
      )}
      {after > 0 && (
        <Button className={style} aria-label={t("moreAfter", { count: after })} onClick={() => turn(1)}>
          {t("after", { count: after })}
          <ArrowRight aria-hidden />
        </Button>
      )}
    </>
  );
}
