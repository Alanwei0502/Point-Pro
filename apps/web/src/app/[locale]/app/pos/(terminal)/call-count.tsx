import { getTranslations } from "next-intl/server";

import { Badge } from "@/components/ui/badge";
import { waitingCalls } from "@/lib/calls";
import { getFloor } from "@/lib/pos";

// 導覽列上正在等店員的客人數。店員停在「待出餐」或「廚房」時，也要知道有客人在叫人。
export async function CallCount() {
  const [floor, t] = await Promise.all([getFloor(), getTranslations("StaffCall")]);
  const count = waitingCalls(floor).length;
  if (count === 0) {
    return null;
  }
  return (
    <Badge className="ml-1.5 bg-destructive text-white tabular-nums">
      <span aria-hidden>{count}</span>
      <span className="sr-only">{t("count", { count })}</span>
    </Badge>
  );
}
