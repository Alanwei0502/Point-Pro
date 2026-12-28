"use client";

import { useTranslations } from "next-intl";
import {
  type ComponentProps,
  createContext,
  startTransition,
  use,
  useActionState,
  useEffect,
  useRef,
} from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import type { ActionState } from "@/lib/action-state";

const PendingContext = createContext(false);

type Props = Omit<ComponentProps<"form">, "action" | "onSubmit"> & {
  action: (state: ActionState, form: FormData) => Promise<ActionState>;
  onSuccess?: (state: ActionState) => void;
  // 成功後清空欄位，用在可以連續新增的表單。
  resetOnSuccess?: boolean;
};

// 呼叫 Server Action 的表單：顯示錯誤訊息，送出期間停用按鈕。
export function ActionForm({ action, onSuccess, resetOnSuccess, children, ...props }: Props) {
  const [state, dispatch, pending] = useActionState(action, {});
  const form = useRef<HTMLFormElement>(null);
  const success = useRef(onSuccess);
  useEffect(() => {
    success.current = onSuccess;
  });
  useEffect(() => {
    if (state.succeededAt) {
      if (resetOnSuccess) {
        form.current?.reset();
      }
      success.current?.(state);
    }
  }, [state, resetOnSuccess]);

  return (
    <PendingContext value={pending}>
      <form
        ref={form}
        {...props}
        // 不用 <form action={dispatch}>：React 會在執行完後清空所有欄位，
        // 送出失敗時使用者就得全部重填。
        onSubmit={(event) => {
          event.preventDefault();
          const submitter = (event.nativeEvent as SubmitEvent).submitter;
          const data = new FormData(event.currentTarget, submitter);
          startTransition(() => dispatch(data));
        }}
      >
        {children}
        <FormError code={state.error} />
      </form>
    </PendingContext>
  );
}

export function SubmitButton({ children, disabled, ...props }: ComponentProps<typeof Button>) {
  const pending = use(PendingContext);
  return (
    <Button type="submit" disabled={pending || disabled} {...props}>
      {children}
    </Button>
  );
}

export function FormError({ code }: { code?: string }) {
  const t = useTranslations("Errors");
  if (!code) {
    return null;
  }
  return (
    <Alert variant="destructive">
      <AlertDescription>{t.has(code as "internal") ? t(code as "internal") : t("internal")}</AlertDescription>
    </Alert>
  );
}
