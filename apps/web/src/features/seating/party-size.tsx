"use client";

import { Minus, Plus } from "lucide-react";
import { useTranslations } from "next-intl";
import { useId, useState } from "react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

const MAX = 50;

// 用餐人數。帶位時手上常拿著菜單，用按的就好；人很多時也能直接輸入。
export function PartySize({ initial }: { initial: number }) {
  const t = useTranslations("Floor");
  const id = useId();
  const [value, setValue] = useState(String(initial));
  const size = Number(value) || 0;
  return (
    <div className="flex items-center gap-2">
      <Label htmlFor={id} className="mr-1">{t("partySize")}</Label>
      <Button
        type="button"
        variant="outline"
        size="icon-lg"
        aria-label={t("fewer")}
        disabled={size <= 1}
        onClick={() => setValue(String(size - 1))}
      >
        <Minus aria-hidden />
      </Button>
      <Input
        id={id}
        name="partySize"
        type="number"
        inputMode="numeric"
        min={1}
        max={MAX}
        required
        value={value}
        onChange={(event) => setValue(event.target.value)}
        className="h-14 w-20 text-center text-3xl font-bold"
      />
      <Button
        type="button"
        variant="outline"
        size="icon-lg"
        aria-label={t("more")}
        disabled={size >= MAX}
        onClick={() => setValue(String(size + 1))}
      >
        <Plus aria-hidden />
      </Button>
    </div>
  );
}
