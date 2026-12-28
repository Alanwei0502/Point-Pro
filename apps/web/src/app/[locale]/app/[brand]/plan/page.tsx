import { getFormatter, getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { RefreshEvery } from "@/components/refresh-every";
import { Badge } from "@/components/ui/badge";
import { load } from "@/lib/api/load";
import { sessionApi } from "@/lib/auth/session";
import { getBrand } from "@/lib/brand";
import { titled } from "@/lib/page-title";

import { openStripe } from "./actions";

export const generateMetadata = titled("Plan.title");

export default async function PlanPage({ params, searchParams }: PageProps<"/[locale]/app/[brand]/plan">) {
  const [{ brand: slug }, { subscribed }] = await Promise.all([params, searchParams]);
  const brand = await getBrand(slug);
  if (brand.role !== "admin") {
    notFound();
  }
  const api = await sessionApi();
  const [plan, t, format] = await Promise.all([
    load(api.GET("/brands/{brand}/subscription", { params: { path: { brand: slug } } })),
    getTranslations("Plan"),
    getFormatter(),
  ]);
  const date = (at: string) => format.dateTime(new Date(at), { dateStyle: "long" });
  const free = plan.plan === "free";
  // 付款完成回到這裡時，Stripe 的通知可能還沒處理完。
  const waiting = free && subscribed !== undefined;

  return (
    <div className="flex max-w-2xl flex-col gap-6">
      <h1 className="text-2xl font-semibold tracking-tight">{t("title")}</h1>
      <section className="flex flex-col gap-3 rounded-lg border p-5">
        <div className="flex items-center gap-3">
          <h2 className="text-xl font-semibold">{t(plan.plan)}</h2>
          {plan.paymentFailed && <Badge variant="destructive">{t("paymentFailed")}</Badge>}
        </div>
        <p>{t("usage", { count: plan.locations, limit: plan.locationLimit })}</p>
        {plan.paymentFailed && <p>{t("paymentFailedHint")}</p>}
        {plan.renewsAt && !plan.paymentFailed && (
          <p className="text-muted-foreground">{t("renews", { date: date(plan.renewsAt) })}</p>
        )}
        {plan.endsAt && <p className="text-muted-foreground">{t("ends", { date: date(plan.endsAt) })}</p>}
        {plan.locations > plan.locationLimit && <p className="text-muted-foreground">{t("overLimit")}</p>}
        {plan.manageable && (
          <ActionForm action={openStripe.bind(null, slug, "portal")} className="flex flex-col items-start gap-2">
            <SubmitButton variant="outline">{t("manage")}</SubmitButton>
          </ActionForm>
        )}
      </section>

      {waiting && (
        <p role="status">
          {t("confirming")}
          <RefreshEvery seconds={3} />
        </p>
      )}
      {free && !waiting && !brand.suspended && (
        <section className="flex flex-col gap-3 rounded-lg border p-5">
          <h2 className="text-xl font-semibold">{t("pro")}</h2>
          <p>{t("proHint", { limit: plan.proLocationLimit })}</p>
          <ActionForm action={openStripe.bind(null, slug, "checkout")} className="flex flex-col items-start gap-2">
            <SubmitButton>{t("subscribe")}</SubmitButton>
          </ActionForm>
        </section>
      )}
    </div>
  );
}
