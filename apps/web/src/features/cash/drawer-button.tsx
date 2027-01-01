import { useTranslations } from "next-intl";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";

import { openDrawer } from "./actions";

// 不結帳直接開錢櫃，例如換零錢或清點。每一次都會記在操作紀錄。
export function DrawerButton({ brand, location }: { brand: string; location: string }) {
  const t = useTranslations("Cash");
  return (
    <ActionForm action={openDrawer.bind(null, brand, location)} successMessage={t("drawerOpened")}>
      <SubmitButton variant="outline">{t("openDrawer")}</SubmitButton>
    </ActionForm>
  );
}
