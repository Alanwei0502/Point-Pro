import { getFormatter, getTranslations } from "next-intl/server";

import { RefreshEvery } from "@/components/refresh-every";
import { api } from "@/lib/api/client";
import { load } from "@/lib/api/load";
import { twd } from "@/lib/money";
import { titled } from "@/lib/page-title";

import { confirmPayment } from "./actions";
import { Confirm } from "./progress";

// 網址本身就是憑證：不讓搜尋引擎收錄，也不把網址帶給外部網站。
export const generateMetadata = titled("Checkout.linePay", { robots: { index: false }, referrer: "no-referrer" });

// 顧客在 LINE Pay 授權或取消之後回到這裡。
export default async function PaymentPage({ params, searchParams }: PageProps<"/[locale]/shop/[brand]/pay/[token]">) {
  const [{ token }, { cancelled }] = await Promise.all([params, searchParams]);
  const [payment, t, format] = await Promise.all([
    load(api.POST("/payments/lookup", { body: { token } })),
    getTranslations("Payment"),
    getFormatter(),
  ]);

  return (
    <main className="mx-auto flex w-full max-w-lg flex-1 flex-col gap-6 px-4 py-10">
      <header>
        <p className="text-muted-foreground">
          {payment.brandName} {payment.locationName}
        </p>
        <h1 className="text-3xl font-semibold tabular-nums">{format.number(payment.total, twd)}</h1>
      </header>
      {payment.status === "pending" && cancelled === undefined ? (
        <Confirm action={confirmPayment.bind(null, token)} />
      ) : payment.status === "confirming" ? (
        <p role="status">
          {t("unknown")}
          <RefreshEvery seconds={5} />
        </p>
      ) : (
        <p>{t(payment.status === "pending" ? "failed" : payment.status)}</p>
      )}
    </main>
  );
}
