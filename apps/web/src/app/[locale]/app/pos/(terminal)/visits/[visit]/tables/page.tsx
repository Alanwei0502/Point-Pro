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
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-6">
      <header>
        <h1 className="text-2xl font-semibold tracking-tight">{t("Visit.move")}</h1>
        <p className="text-muted-foreground">
          {[current.map((table) => table.name).join("、"), t("Floor.people", { count: people })].join(" · ")}
        </p>
      </header>
      <p className="text-sm">{t("Visit.moveHint")}</p>
      <ActionForm action={moveVisit.bind(null, brand.slug, location.slug, id)} className="flex flex-col gap-6">
        <TablePicker floor={floor} chosen={current.map((table) => table.id)} visit={id} />
        <SubmitButton size="lg">{t("Visit.move")}</SubmitButton>
      </ActionForm>
    </div>
  );
}
