import "server-only";

import { getTranslations } from "next-intl/server";

import { load } from "@/lib/api/load";
import { sessionApi } from "@/lib/auth/session";
import { type OptionGroupContent, withoutNames } from "@/lib/option-groups";

// 品牌的常用選項群組，以及還沒加入的範例。
export async function getPresets(brand: string) {
  const api = await sessionApi();
  const [presets, examples] = await Promise.all([
    load(api.GET("/brands/{brand}/menu/option-group-presets", { params: { path: { brand } } })),
    getExamples(),
  ]);
  return { presets, examples: withoutNames(examples, presets) };
}

// 範例只放不用加價的群組：價格每家店都不同，猜一個反而容易忘記改。
async function getExamples(): Promise<OptionGroupContent[]> {
  const t = await getTranslations("OptionPresets");
  const group = (name: string, minSelect: number, maxSelect: number, options: string[]) => ({
    name,
    minSelect,
    maxSelect,
    options: options.map((option) => ({ name: option, priceDelta: 0 })),
  });
  return [
    group(t("spice"), 1, 1, [t("spiceNone"), t("spiceMild"), t("spiceMedium"), t("spiceHot")]),
    group(t("sweetness"), 1, 1, [
      t("sugarFull"),
      t("sugarLess"),
      t("sugarHalf"),
      t("sugarLight"),
      t("sugarNone"),
    ]),
    group(t("ice"), 1, 1, [t("iceRegular"), t("iceLess"), t("iceNone"), t("iceHot")]),
    group(t("leaveOut"), 0, 3, [t("scallion"), t("garlic"), t("cilantro")]),
  ];
}
