"use client";

import { ArrowLeft, Delete } from "lucide-react";
import { useTranslations } from "next-intl";
import { useEffect, useState } from "react";
import { flushSync } from "react-dom";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { lastActivity } from "@/lib/last-activity";
import type { RecentOperator } from "@/lib/recent-operators";

import { enterPin } from "./actions";

const PIN_LENGTH = 6;
const OTHER = "other";

// 換人：點自己的名字，再按 PIN。沒有在這台裝置上操作過的人要輸入員工編號。
export function PinForm({ operators }: { operators: RecentOperator[] }) {
  const t = useTranslations("Pos");
  const [chosen, setChosen] = useState<RecentOperator | typeof OTHER>();
  const [pin, setPin] = useState("");
  useEffect(() => lastActivity.clear(), []);

  if (operators.length > 0 && !chosen) {
    return (
      <section className="flex flex-col gap-3">
        <h2 className="font-medium">{t("who")}</h2>
        <ul className="grid grid-cols-2 gap-2">
          {operators.map((o) => (
            <li key={o.employeeNumber}>
              <Button variant="outline" className="h-16 w-full text-lg pointer-coarse:h-16" onClick={() => setChosen(o)}>
                <span className="truncate">{o.name}</span>
              </Button>
            </li>
          ))}
        </ul>
        <Button variant="ghost" size="lg" onClick={() => setChosen(OTHER)}>
          {t("other")}
        </Button>
      </section>
    );
  }

  const known = chosen && chosen !== OTHER ? chosen : undefined;
  return (
    <ActionForm
      action={async (previous, form) => {
        const result = await enterPin(previous, form);
        setPin(""); // PIN 錯了要整個重按。
        return result;
      }}
      className="flex flex-col gap-4"
    >
      {operators.length > 0 && (
        <div className="flex items-center gap-2">
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label={t("back")}
            onClick={() => {
              setChosen(undefined);
              setPin("");
            }}
          >
            <ArrowLeft aria-hidden />
          </Button>
          <h2 className="truncate text-xl font-semibold">{known?.name ?? t("other")}</h2>
        </div>
      )}
      {known ? (
        <input type="hidden" name="employeeNumber" value={known.employeeNumber} />
      ) : (
        <Field
          name="employeeNumber"
          label={t("employeeNumber")}
          inputMode="numeric"
          pattern="[0-9]{1,6}"
          autoComplete="off"
          autoFocus
          required
        />
      )}
      <Field
        name="pin"
        label={t("pin")}
        type="password"
        // 下面就有數字鍵，平板不用再跳出系統的鍵盤把它蓋住。接實體鍵盤的櫃檯機仍然可以打字。
        inputMode="none"
        pattern={`[0-9]{${PIN_LENGTH}}`}
        maxLength={PIN_LENGTH}
        // 多人共用的裝置，不要讓瀏覽器記住。
        autoComplete="off"
        autoFocus={known !== undefined}
        required
        value={pin}
        onChange={(event) => setPin(event.target.value)}
        className="text-center text-xl tracking-[0.5em]"
      />
      <Keypad
        onDigit={(digit, form) => {
          if (pin.length >= PIN_LENGTH) {
            return;
          }
          const next = pin + digit;
          flushSync(() => setPin(next)); // 送出時讀的是欄位的內容，要先更新。
          if (next.length === PIN_LENGTH) {
            form?.requestSubmit();
          }
        }}
        onDelete={() => setPin(pin.slice(0, -1))}
      />
      <SubmitButton size="lg" className="text-base">
        {t("enter")}
      </SubmitButton>
    </ActionForm>
  );
}

function Keypad({
  onDigit,
  onDelete,
}: {
  onDigit: (digit: string, form: HTMLFormElement | null) => void;
  onDelete: () => void;
}) {
  const t = useTranslations("Pos");
  // 按鈕元件在觸控裝置上有自己的高度，要一起覆寫。
  const key = "h-14 w-full text-2xl tabular-nums pointer-coarse:h-14";
  const digit = (d: string) => (
    <Button key={d} type="button" variant="outline" className={key} onClick={(e) => onDigit(d, e.currentTarget.form)}>
      {d}
    </Button>
  );
  return (
    <div role="group" aria-label={t("keypad")} className="grid grid-cols-3 gap-2">
      {["1", "2", "3", "4", "5", "6", "7", "8", "9"].map(digit)}
      <span />
      {digit("0")}
      <Button type="button" variant="ghost" className={key} aria-label={t("delete")} onClick={onDelete}>
        <Delete aria-hidden className="size-6" />
      </Button>
    </div>
  );
}
