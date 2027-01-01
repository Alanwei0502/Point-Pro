"use server";

import { redirect } from "next/navigation";

import type { ActionState } from "@/lib/action-state";
import { attempt, save, savePublic, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import type { components } from "@/lib/api/schema";
import { sessionApi } from "@/lib/auth/session";
import type { OptionGroupContent } from "@/lib/option-groups";

export async function createCategory(brand: string, _: ActionState, form: FormData): Promise<ActionState> {
  const api = await sessionApi();
  return savePublic(brand, async () => {
    unwrap(
      await api.POST("/brands/{brand}/menu/categories", {
        params: { path: { brand } },
        body: { name: text(form, "name"), stationId: text(form, "stationId") || undefined },
      }),
    );
  });
}

export async function updateCategory(
  brand: string,
  category: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return savePublic(brand, async () => {
    unwrap(
      await api.PUT("/brands/{brand}/menu/categories/{category}", {
        params: { path: { brand, category } },
        body: { name: text(form, "name"), stationId: text(form, "stationId") || undefined },
      }),
    );
  });
}

export async function deleteCategory(brand: string, category: string): Promise<ActionState> {
  const api = await sessionApi();
  return savePublic(brand, async () => {
    unwrap(
      await api.DELETE("/brands/{brand}/menu/categories/{category}", {
        params: { path: { brand, category } },
      }),
    );
  });
}

// categoryId 是 null 時調整分類的順序，否則調整該分類底下的餐點。
export async function orderMenu(brand: string, categoryId: string | null, ids: string[]): Promise<ActionState> {
  const api = await sessionApi();
  return savePublic(brand, async () => {
    unwrap(
      await api.PUT("/brands/{brand}/menu/order", {
        params: { path: { brand } },
        body: { categoryId: categoryId ?? undefined, ids },
      }),
    );
  });
}

export async function saveItem(
  brand: string,
  item: string | null,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return savePublic(brand, async () => {
    const body: components["schemas"]["MenuItemInput"] = {
      categoryId: text(form, "categoryId"),
      name: text(form, "name"),
      description: text(form, "description"),
      price: Number(text(form, "price")),
      imageKey: text(form, "imageKey") || undefined,
      // 選項與套餐分組是巢狀資料，表單欄位表達不了，所以用 JSON 傳；內容由 Go API 依契約檢查。
      optionGroups: JSON.parse(text(form, "optionGroups") || "[]"),
      setGroups: JSON.parse(text(form, "setGroups") || "[]"),
    };
    if (item) {
      unwrap(
        await api.PUT("/brands/{brand}/menu/items/{item}", { params: { path: { brand, item } }, body }),
      );
    } else {
      unwrap(await api.POST("/brands/{brand}/menu/items", { params: { path: { brand } }, body }));
    }
    redirect(`/${brand}/menu`);
  });
}

export async function deleteItem(brand: string, item: string): Promise<ActionState> {
  const api = await sessionApi();
  return savePublic(brand, async () => {
    unwrap(await api.DELETE("/brands/{brand}/menu/items/{item}", { params: { path: { brand, item } } }));
  });
}

export async function createPreset(brand: string, group: OptionGroupContent): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.POST("/brands/{brand}/menu/option-group-presets", { params: { path: { brand } }, body: group }),
    );
  });
}

// 和餐點的 optionGroups 一樣，巢狀資料用 JSON 傳，內容由 Go API 檢查。
export async function savePreset(
  brand: string,
  preset: string | null,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const group: OptionGroupContent = JSON.parse(text(form, "group"));
  if (!preset) {
    return createPreset(brand, group);
  }
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/menu/option-group-presets/{preset}", {
        params: { path: { brand, preset } },
        body: group,
      }),
    );
  });
}

export async function deletePreset(brand: string, preset: string): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.DELETE("/brands/{brand}/menu/option-group-presets/{preset}", {
        params: { path: { brand, preset } },
      }),
    );
  });
}

export async function createImageUpload(brand: string, contentType: string, size: number): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () =>
    unwrap(
      await api.POST("/brands/{brand}/menu/images", {
        params: { path: { brand } },
        // 使用者選了不支援的類型時，由 Go API 拒絕。
        body: { contentType: contentType as "image/png", size },
      }),
    ),
  );
}

export async function saveStation(
  brand: string,
  station: string | null,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    const body = { name: text(form, "name") };
    if (station) {
      unwrap(await api.PUT("/brands/{brand}/stations/{station}", { params: { path: { brand, station } }, body }));
    } else {
      unwrap(await api.POST("/brands/{brand}/stations", { params: { path: { brand } }, body }));
    }
  });
}

export async function deleteStation(brand: string, station: string): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(await api.DELETE("/brands/{brand}/stations/{station}", { params: { path: { brand, station } } }));
  });
}
