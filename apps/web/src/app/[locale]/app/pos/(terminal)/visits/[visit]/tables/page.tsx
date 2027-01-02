import { redirect } from "next/navigation";
import { getTranslations } from "next-intl/server";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { TablePicker } from "@/features/seating/table-picker";
import { load } from "@/lib/api/load";
import { apiVia } from "@/lib/auth/via";
import { titled } from "@/lib/page-title";
import { getTerminal } from "@/lib/pos";

import { moveVisit } from "../../../actions";

export const generateMetadata = titled("Visit.move");

// 用餐中換桌：原本的桌子已經選好，也可以多加一張或少掉一張。
export default async function MovePage({ params }: PageProps<"/[locale]/app/pos/visits/[visit]/tables">) {
  const [{ brand, location }, { visit: id }] = await Promise.all([getTerminal(), params]);
  const api = await apiVia("operator");
  const [floor, t] = await Promise.all([
    load(
      api.GET("/brands/{brand}/locations/{location}/floor", {
        params: { path: { brand: brand.slug, location: location.slug } },
      }),
      "/pos",
    ),
    getTranslations(),
  ]);
  const current = floor.tables.filter((table) => table.visitId === id);
  if (current.length === 0) {
    redirect(`/pos/visits/${id}`); // 已經離席
  }
  const people = floor.visits.find((v) => v.id === id)?.partySize ?? 0;

  return (
    <div data-fill="lg" className="flex flex-1 flex-col lg:min-h-0">
      <ActionForm action={moveVisit.bind(null, brand.slug, location.slug, id)} className="flex flex-1 flex-col gap-2 lg:min-h-0">
        <div className="contents md:flex md:items-center md:gap-4">
          <h1 className="shrink-0 text-2xl font-bold">{t("Visit.move")}</h1>
          <div className="min-w-0 text-pretty">
            <p className="text-xl font-semibold">
              {[current.map((table) => table.name).join("、"), t("Floor.people", { count: people })].join(" · ")}
            </p>
            <p className="text-base text-muted-foreground">{t("Visit.moveHint")}</p>
          </div>
          <div className="sticky bottom-0 order-last -mx-2 bg-background p-2 md:static md:order-none md:m-0 md:ml-auto md:p-0">
            <SubmitButton size="lg" className="w-full text-2xl font-semibold md:w-56">
              {t("Visit.move")}
            </SubmitButton>
          </div>
        </div>
        <TablePicker floor={floor} chosen={current.map((table) => table.id)} visit={id} />
      </ActionForm>
    </div>
  );
}
