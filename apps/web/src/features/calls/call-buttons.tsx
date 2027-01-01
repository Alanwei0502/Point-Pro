import { useTranslations } from "next-intl";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import type { components } from "@/lib/api/schema";

import { callStaff } from "./actions";

type Kind = components["schemas"]["StaffCallKind"];

// 客人呼叫店員的按鈕。同桌的人已經按過時不能再按，直到店員處理完。
export function CallButtons({ token, kinds, waiting }: { token: string; kinds: Kind[]; waiting: Kind[] }) {
  const t = useTranslations("StaffCall");
  const called = kinds.filter((kind) => waiting.includes(kind));
  return (
    <section aria-label={t("label")} className="flex flex-col gap-2">
      <div className="flex flex-wrap gap-2">
        {kinds.map((kind) => (
          <ActionForm key={kind} action={callStaff.bind(null, token, kind)} className="flex flex-col gap-2">
            <SubmitButton variant="outline" size="lg" disabled={called.includes(kind)}>
              {t(`guest.${kind}`)}
            </SubmitButton>
          </ActionForm>
        ))}
      </div>
      {/* 外層一直都在，內容改變時螢幕閱讀器才會唸出來。 */}
      <p role="status" className="text-sm text-muted-foreground">
        {called.length > 0 && t("called", { kinds: called.map((kind) => t(`guest.${kind}`)).join("、") })}
      </p>
    </section>
  );
}
