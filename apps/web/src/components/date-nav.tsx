import { useTranslations } from "next-intl";

import { ButtonLink } from "@/components/button-link";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { addDays } from "@/lib/date";

// 切換日期。日期放在網址的 ?date=，重新整理也不會不見。
export function DateNav({ href, date }: { href: string; date: string }) {
  const t = useTranslations("DateNav");
  return (
    <div className="flex flex-wrap items-center gap-2">
      <ButtonLink href={`${href}?date=${addDays(date, -1)}`} variant="outline">
        {t("previous")}
      </ButtonLink>
      <ButtonLink href={`${href}?date=${addDays(date, 1)}`} variant="outline">
        {t("next")}
      </ButtonLink>
      <form className="flex gap-2">
        {/* key 讓換日期之後，輸入框跟著顯示新的日期。 */}
        <Input key={date} type="date" name="date" aria-label={t("date")} defaultValue={date} required />
        <Button type="submit" variant="outline">
          {t("go")}
        </Button>
      </form>
    </div>
  );
}
