import { Minus, Plus } from "lucide-react";
import { useTranslations } from "next-intl";

import { Button } from "@/components/ui/button";
import { MAX_QUANTITY } from "@/lib/cart";

// 份數加減。min 是 0 時，減到 0 就是移除。
export function Quantity({
  value,
  min = 0,
  max = MAX_QUANTITY,
  label,
  onChange,
}: {
  value: number;
  min?: number;
  max?: number;
  label: string;
  onChange: (value: number) => void;
}) {
  const t = useTranslations("Ordering");
  return (
    <div className="flex items-center gap-1">
      <Button
        type="button"
        variant="outline"
        size="icon"
        aria-label={t("less", { name: label })}
        disabled={value <= min}
        onClick={() => onChange(value - 1)}
      >
        <Minus aria-hidden />
      </Button>
      <span aria-live="polite" className="w-8 text-center tabular-nums pos:w-10 pos:text-2xl pos:font-bold">
        {value}
      </span>
      <Button
        type="button"
        variant="outline"
        size="icon"
        aria-label={t("more", { name: label })}
        disabled={value >= max}
        onClick={() => onChange(value + 1)}
      >
        <Plus aria-hidden />
      </Button>
    </div>
  );
}
