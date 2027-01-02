import { getFormatter, getTranslations } from "next-intl/server";
import { cookies } from "next/headers";
import { redirect } from "next/navigation";

import { Link } from "@/components/link";
import { RefreshEvery } from "@/components/refresh-every";
import { buttonVariants } from "@/components/ui/button";
import { guestApi } from "@/lib/api/guest";
import { load } from "@/lib/api/load";
import { VISIT_COOKIE } from "@/lib/auth/cookies";
import { twd } from "@/lib/money";
import { titled } from "@/lib/page-title";

import { confirmPayment } from "./actions";
import { Confirm } from "./progress";

// 網址本身就是憑證：不讓搜尋引擎收錄，也不把網址帶給外部網站。
export const generateMetadata = titled("Checkout.linePay", { robots: { index: false }, referrer: "no-referrer" });

// 顧客在 LINE Pay 授權或取消之後回到這裡。
export default async function PaymentPage({ params, searchParams }: PageProps<"/[locale]/shop/[brand]/pay/[token]">) {
  const api = await guestApi();
  const [{ token }, { cancelled }] = await Promise.all([params, searchParams]);
  const [payment, t, format] = await Promise.all([
    load(api.POST("/payments/lookup", { body: { token } })),
    getTranslations("Payment"),
    getFormatter(),
  ]);

  // 線上外帶有自己的訂單頁，付款的 token 也看得到。還沒扣款的先留在這裡完成付款。
  const confirming = payment.status === "pending" && cancelled === undefined;
  if (payment.takeout && !confirming) {
    redirect(`/t/${token}${payment.status === "pending" || payment.status === "failed" ? "?failed=1" : ""}`);
  }

  // 換了瀏覽器（例如從 LINE 的內建瀏覽器回來）或外帶付款時沒有這個 cookie，就不顯示連結。
  const visit = (await cookies()).get(VISIT_COOKIE)?.value;
  const backTo = payment.takeout ? `/t/${token}` : visit && `/o/${encodeURIComponent(visit)}`;
  const back = backTo && (
    <Link href={backTo} className={buttonVariants({ variant: "outline" })}>
      {t(payment.takeout ? "backToTakeout" : "back")}
    </Link>
  );

  return (
    <main className="mx-auto flex w-full max-w-lg flex-1 flex-col gap-6 px-4 py-10">
      <header>
        <p className="text-muted-foreground">
          {payment.brandName} {payment.locationName}
        </p>
        <h1 className="text-3xl font-semibold tabular-nums">{format.number(payment.total, twd)}</h1>
      </header>
      {confirming ? (
        <Confirm action={confirmPayment.bind(null, token)}>{back}</Confirm>
      ) : payment.status === "confirming" ? (
        <p role="status">
          {t("unknown")}
          <RefreshEvery seconds={5} />
        </p>
      ) : (
        <div className="flex flex-col items-start gap-4">
          <p>{t(payment.status === "pending" ? "failed" : payment.status)}</p>
          {back}
        </div>
      )}
    </main>
  );
}
