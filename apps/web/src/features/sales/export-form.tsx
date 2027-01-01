import { useTranslations } from "next-intl";

import { Field } from "@/components/forms/field";
import { FormError } from "@/components/forms/action-form";
import { Button } from "@/components/ui/button";

type Props = {
  action: string;
  // 門市當地的今天，還沒發生的日期不用選。
  today: string;
  from?: string;
  until?: string;
  error?: string;
};

// 下載帳單明細。是一般的表單，由瀏覽器直接下載檔案。
export function ExportForm({ action, today, from, until, error }: Props) {
  const t = useTranslations("Sales");
  return (
    <section id="export" className="flex flex-col gap-3 border-t pt-6">
      <div>
        <h2 className="text-lg font-semibold">{t("export")}</h2>
        <p className="text-sm text-muted-foreground">{t("exportHint")}</p>
      </div>
      <form action={action} method="get" className="flex flex-wrap items-end gap-3">
        <Field
          key={`from-${from}`}
          name="from"
          type="date"
          label={t("exportFrom")}
          defaultValue={from ?? `${today.slice(0, 8)}01`}
          max={today}
          required
        />
        <Field
          key={`until-${until}`}
          name="until"
          type="date"
          label={t("exportUntil")}
          defaultValue={until ?? today}
          max={today}
          required
        />
        <Button type="submit" variant="outline">
          {t("exportDownload")}
        </Button>
      </form>
      <FormError code={error} />
    </section>
  );
}
