import { ArrowDownIcon, ArrowUpIcon } from "lucide-react";
import { getFormatter, getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";

import { ButtonLink } from "@/components/button-link";
import { CategoryNav, categoryAnchor } from "@/components/category-nav";
import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field, nameInput } from "@/components/forms/field";
import { FormDialog } from "@/components/forms/form-dialog";
import { Link } from "@/components/link";
import { MenuImage } from "@/components/menu-image";
import { Badge } from "@/components/ui/badge";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { load } from "@/lib/api/load";
import { sessionApi } from "@/lib/auth/session";
import { getBrand } from "@/lib/brand";
import { twd } from "@/lib/money";
import { moved } from "@/lib/order";
import { titled } from "@/lib/page-title";

import { createCategory, deleteCategory, deleteItem, orderMenu, updateCategory } from "./actions";

export const generateMetadata = titled("Menu.title");

export default async function MenuPage({ params }: PageProps<"/[locale]/app/[brand]/menu">) {
  const { brand: slug } = await params;
  const brand = await getBrand(slug);
  if (brand.role !== "admin") {
    notFound();
  }
  const api = await sessionApi();
  const [{ categories }, stations, t, format] = await Promise.all([
    load(api.GET("/brands/{brand}/menu", { params: { path: { brand: slug } } })),
    load(api.GET("/brands/{brand}/stations", { params: { path: { brand: slug } } })),
    getTranslations(),
    getFormatter(),
  ]);

  return (
    <div className="flex flex-col gap-10">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold tracking-tight">{t("Menu.title")}</h1>
        <div className="flex flex-wrap gap-2">
          <ButtonLink href={`/${slug}/menu/options`} variant="outline">
            {t("OptionPresets.title")}
          </ButtonLink>
          <ButtonLink href={`/${slug}/menu/stations`} variant="outline">
            {t("Stations.title")}
          </ButtonLink>
          <FormDialog
            trigger={t("Menu.addCategory")}
            triggerProps={{ variant: "outline" }}
            title={t("Menu.addCategory")}
            submit={t("Common.save")}
            action={createCategory.bind(null, slug)}
          >
            <Field name="name" label={t("Menu.categoryName")} {...nameInput} />
            <StationField stations={stations} />
          </FormDialog>
          {categories.length > 0 && (
            <ButtonLink href={`/${slug}/menu/new`}>
              {t("Menu.addItem")}
            </ButtonLink>
          )}
        </div>
      </div>
      {categories.length === 0 && <p className="text-muted-foreground">{t("Menu.empty")}</p>}

      <CategoryNav categories={categories} />
      {categories.map((category, index) => (
        <section key={category.id} {...categoryAnchor(category)}>
          <div className="flex items-center gap-1">
            <h2 className="mr-auto text-lg font-semibold">{category.name}</h2>
            <Move
              name={category.name}
              up={order(slug, null, categories, index, -1)}
              down={order(slug, null, categories, index, 1)}
            />
            <FormDialog
              trigger={t("Common.edit")}
              triggerProps={{ variant: "ghost", size: "sm" }}
              title={t("Menu.editCategory")}
              submit={t("Common.save")}
              subject={category.name}
              action={updateCategory.bind(null, slug, category.id)}
            >
              <Field name="name" label={t("Menu.categoryName")} defaultValue={category.name} {...nameInput} />
              <StationField stations={stations} value={category.stationId} />
            </FormDialog>
            <FormDialog
              trigger={t("Common.delete")}
              triggerProps={{ variant: "ghost", size: "sm" }}
              title={t("Menu.deleteCategory")}
              submit={t("Common.delete")}
              submitProps={{ variant: "destructive" }}
              subject={category.name}
              action={deleteCategory.bind(null, slug, category.id)}
            >
              <p className="text-sm">{t("Common.deleteConfirm", { name: category.name })}</p>
            </FormDialog>
          </div>
          {category.items.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t("Menu.emptyCategory")}</p>
          ) : (
            <ul className="divide-y rounded-lg border">
              {category.items.map((item, i) => (
                <li key={item.id} className="flex items-center gap-3 p-3">
                  <MenuImage src={item.imageUrl} className="size-14" />
                  <div className="mr-auto min-w-0">
                    <Link
                      href={`/${slug}/menu/${item.id}`}
                      className="font-medium underline-offset-4 hover:underline"
                    >
                      {item.name}
                    </Link>{" "}
                    {item.setGroups.length > 0 && <Badge variant="secondary">{t("Menu.setMeal")}</Badge>}
                    <p className="text-sm text-muted-foreground">{format.number(item.price, twd)}</p>
                  </div>
                  <Move
                    name={item.name}
                    up={order(slug, category.id, category.items, i, -1)}
                    down={order(slug, category.id, category.items, i, 1)}
                  />
                  <FormDialog
                    trigger={t("Common.delete")}
                    triggerProps={{ variant: "ghost", size: "sm" }}
                    title={t("Menu.deleteItem")}
                    submit={t("Common.delete")}
                    submitProps={{ variant: "destructive" }}
                    subject={item.name}
                    action={deleteItem.bind(null, slug, item.id)}
                  >
                    <p className="text-sm">{t("Common.deleteConfirm", { name: item.name })}</p>
                  </FormDialog>
                </li>
              ))}
            </ul>
          )}
        </section>
      ))}
    </div>
  );
}

// 分類在哪一個出餐區做。品牌沒有分區時不顯示。
async function StationField({ stations, value = "" }: { stations: { id: string; name: string }[]; value?: string }) {
  const t = await getTranslations("Stations");
  if (stations.length === 0) {
    return null;
  }
  return (
    <Field name="stationId" label={t("title")}>
      <NativeSelect id="stationId" name="stationId" defaultValue={value}>
        <NativeSelectOption value="">{t("none")}</NativeSelectOption>
        {stations.map((s) => (
          <NativeSelectOption key={s.id} value={s.id}>
            {s.name}
          </NativeSelectOption>
        ))}
      </NativeSelect>
    </Field>
  );
}

type OrderAction = (() => ReturnType<typeof orderMenu>) | undefined;

// 已經在最前面或最後面時沒有動作，按鈕會停用。
function order(
  brand: string,
  category: string | null,
  list: { id: string }[],
  index: number,
  delta: -1 | 1,
): OrderAction {
  const next = moved(list, index, delta);
  return next && orderMenu.bind(null, brand, category, next.map((x) => x.id));
}

async function Move({ name, up, down }: { name: string; up: OrderAction; down: OrderAction }) {
  const t = await getTranslations("Menu");
  return (
    <>
      {[
        { action: up, label: t("moveUp", { name }), icon: <ArrowUpIcon /> },
        { action: down, label: t("moveDown", { name }), icon: <ArrowDownIcon /> },
      ].map(({ action, label, icon }) =>
        action ? (
          <ActionForm key={label} action={action}>
            <SubmitButton variant="ghost" size="icon-sm" aria-label={label}>
              {icon}
            </SubmitButton>
          </ActionForm>
        ) : (
          <span key={label} className="size-7 pointer-coarse:size-10" />
        ),
      )}
    </>
  );
}
