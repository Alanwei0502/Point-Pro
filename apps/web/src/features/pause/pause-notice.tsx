import { useTranslations } from "next-intl";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { RefreshAt } from "@/components/refresh-at";
import type { components } from "@/lib/api/schema";

import { resumeOrdering } from "./actions";

type Props = { brand: string; location: string; pause: components["schemas"]["OrderingPause"] };

// 每一台門市裝置的每一頁都看得到：暫停是別人按的，也要知道顧客為什麼點不了餐。
export function PauseNotice({ brand, location, pause }: Props) {
  const t = useTranslations("Pause");
  return (
    <div className="w-full px-4 pt-4">
      <RefreshAt time={pause.until} />
      <div role="status" className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-amber-400 bg-amber-300 px-3 py-2 text-black">
        <p className="text-sm font-medium">{t("paused", { time: pause.localTime })}</p>
        <ActionForm action={resumeOrdering.bind(null, brand, location)}>
          <SubmitButton size="sm">{t("resume")}</SubmitButton>
        </ActionForm>
      </div>
    </div>
  );
}
