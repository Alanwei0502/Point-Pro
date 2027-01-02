"use client";

import { cn } from "cn";
import { LoaderCircle } from "lucide-react";
import { useTranslations } from "next-intl";
import {
  type ComponentProps,
  createContext,
  startTransition,
  use,
  useActionState,
  useEffect,
  useRef,
  useState,
} from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import type { ActionState } from "@/lib/action-state";
import { replyOf } from "@/lib/reply";
import { RequestId } from "@/lib/request-id";

const PendingContext = createContext(false);

type Props = Omit<ComponentProps<"form">, "action" | "onSubmit"> & {
  action: (state: ActionState, form: FormData) => Promise<ActionState>;
  onSuccess?: (state: ActionState) => void;
  // 成功後清空欄位，用在可以連續新增的表單。
  resetOnSuccess?: boolean;
  // 成功後畫面沒有其他變化時，要告訴使用者已經存好了。
  successMessage?: string;
  // 送出時多帶一個 requestId 欄位，沒收到回應再送時會相同，讓 API 不要重複新增。
  withRequestId?: boolean;
};

// 呼叫 Server Action 的表單：顯示錯誤訊息，送出期間停用按鈕。
export function ActionForm({ action, onSuccess, resetOnSuccess, successMessage, withRequestId, children, ...props }: Props) {
  const [requestId] = useState(() => new RequestId());
  const [state, dispatch, pending] = useActionState<ActionState, FormData>(async (previous, form) => {
    let result: ActionState = {};
    try {
      result = await replyOf(action(previous, form));
      return result;
    } finally {
      requestId.settle(result.error); // redirect() 會丟例外離開，那也是成功。
    }
  }, {});
  const [edited, setEdited] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const success = useRef(onSuccess);
  useEffect(() => {
    success.current = onSuccess;
  });
  // 離開再回到這一頁時，Next.js 會讓保留的畫面重新執行 effect。同一次成功只處理一次，
  // 否則關掉的對話框會又打開，填到一半的內容也會被清空。
  const handled = useRef<ActionState>(undefined);
  useEffect(() => {
    if (state.succeededAt && handled.current !== state) {
      handled.current = state;
      if (resetOnSuccess) {
        form.current?.reset();
      }
      success.current?.(state);
    }
  }, [state, resetOnSuccess]);

  // 又改了內容就不再顯示「已儲存」。
  const succeeded = successMessage && state.succeededAt && !pending && !edited;

  return (
    <PendingContext value={pending}>
      <form
        ref={form}
        // JavaScript 還沒載入就送出時，瀏覽器預設會把欄位（例如 PIN）放進網址。
        method="post"
        onInput={() => setEdited(true)}
        onClick={(event) => {
          // 新增或移除一列的按鈕也是修改，但不會觸發 input。
          if ((event.target as Element).closest('button[type="button"]')) {
            setEdited(true);
          }
        }}
        {...props}
        // 不用 <form action={dispatch}>：React 會在執行完後清空所有欄位，
        // 送出失敗時使用者就得全部重填。
        onSubmit={(event) => {
          event.preventDefault();
          if (pending) {
            return;
          }
          setEdited(false);
          const submitter = (event.nativeEvent as SubmitEvent).submitter;
          const data = new FormData(event.currentTarget, submitter);
          if (withRequestId) {
            data.set("requestId", requestId.take());
          }
          startTransition(() => dispatch(data));
        }}
      >
        {children}
        <FormError code={state.error} subject={state.subject} />
        {successMessage && (
          // 外層一直都在，內容改變時螢幕閱讀器才會唸出來。
          <p role="status" className={succeeded ? "text-sm pos:text-base" : "sr-only"}>
            {succeeded && successMessage}
          </p>
        )}
      </form>
    </PendingContext>
  );
}

export function SubmitButton({ children, disabled, className, ...props }: ComponentProps<typeof Button>) {
  const pending = use(PendingContext);
  return (
    <Button
      type="submit"
      disabled={pending || disabled}
      // 送出期間仍然可以有焦點，否則用鍵盤的人會被丟回頁首。
      focusableWhenDisabled={pending}
      aria-busy={pending}
      className={cn("relative", className)}
      {...props}
    >
      {/* 文字留著但看不見：按鈕寬度不變，螢幕閱讀器也還讀得到名稱。 */}
      <span className={cn("inline-flex items-center gap-1.5", pending && "opacity-0")}>{children}</span>
      {pending && <LoaderCircle aria-hidden className="absolute animate-spin" />}
    </Button>
  );
}

export function FormError({ code, subject = "" }: { code?: string; subject?: string }) {
  const t = useTranslations("Errors");
  if (!code) {
    return null;
  }
  return (
    <Alert variant="destructive">
      <AlertDescription>{t.has(code as "internal") ? t(code as "internal", { subject }) : t("internal")}</AlertDescription>
    </Alert>
  );
}
