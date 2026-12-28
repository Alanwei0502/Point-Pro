import { Minus, Plus } from "lucide-react";
import { useTranslations } from "next-intl";

import { Button } from "@/components/ui/button";

// 用按鈕加減的數字，手指也按得準。
export function Stepper({
  label,
  value,
  min,
  max,
  onChange,
}: {
  label: string;
  value: number;
  min: number;
  max: number;
  onChange: (value: number) => void;
}) {
  const t = useTranslations("FloorPlan");
  return (
    <div role="group" aria-label={label} className="flex flex-col gap-1.5">
      <span className="text-sm font-medium">{label}</span>
      <div className="flex items-center gap-1">
        <Button
          variant="outline"
          size="icon"
          aria-label={t("decrease", { label })}
          disabled={value <= min}
          focusableWhenDisabled
          onClick={() => onChange(value - 1)}
        >
          <Minus aria-hidden />
        </Button>
        <output className="w-8 text-center tabular-nums">{value}</output>
        <Button
          variant="outline"
          size="icon"
          aria-label={t("increase", { label })}
          disabled={value >= max}
          focusableWhenDisabled
          onClick={() => onChange(value + 1)}
        >
          <Plus aria-hidden />
        </Button>
      </div>
    </div>
  );
}
