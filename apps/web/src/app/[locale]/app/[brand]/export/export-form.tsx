"use client";

import { useTranslations } from "next-intl";
import { useState } from "react";

import { FormError } from "@/components/forms/action-form";
import { Button } from "@/components/ui/button";

export function ExportForm({ action, error }: { action: string; error?: string }) {
  const t = useTranslations("Export");
  const [submitted, setSubmitted] = useState(false);
  return (
    <form action={action} method="get" onSubmit={() => setSubmitted(true)} className="flex flex-col items-start gap-3">
      <Button type="submit">{t("download")}</Button>
      <FormError code={submitted ? undefined : error} />
    </form>
  );
}
