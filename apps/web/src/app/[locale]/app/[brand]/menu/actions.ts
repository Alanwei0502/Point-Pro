"use server";

import { revalidatePath } from "next/cache";
import { redirect } from "next/navigation";

import type { ActionState } from "@/lib/action-state";
import { attempt, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import type { components } from "@/lib/api/schema";
import { sessionApi } from "@/lib/auth/session";

export async function createCategory(brand: string, _: ActionState, form: FormData): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    unwrap(
      await api.POST("/brands/{brand}/menu/categories", {
        params: { path: { brand } },
        body: { name: text(form, "name") },
      }),
    );
    revalidatePath("/", "layout");
  });
}

export async function renameCategory(
  brand: string,
  category: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/menu/categories/{category}", {
        params: { path: { brand, category } },
        body: { name: text(form, "name") },
      }),
    );
    revalidatePath("/", "layout");
  });
}

export async function deleteCategory(brand: string, category: string): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    unwrap(
      await api.DELETE("/brands/{brand}/menu/categories/{category}", {
        params: { path: { brand, category } },
      }),
    );
    revalidatePath("/", "layout");
  });
}

// categoryId 是 null 時調整分類的順序，否則調整該分類底下的餐點。
export async function orderMenu(brand: string, categoryId: string | null, ids: string[]): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/menu/order", {
        params: { path: { brand } },
        body: { categoryId: categoryId ?? undefined, ids },
      }),
    );
    revalidatePath("/", "layout");
  });
}

export async function saveItem(
  brand: string,
  item: string | null,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    const body: components["schemas"]["MenuItemInput"] = {
      categoryId: text(form, "categoryId"),
      name: text(form, "name"),
      description: text(form, "description"),
      price: Number(text(form, "price")),
      imageKey: text(form, "imageKey") || undefined,
      // 選項是巢狀資料，表單欄位表達不了，所以用 JSON 傳；內容由 Go API 依契約檢查。
      optionGroups: JSON.parse(text(form, "optionGroups") || "[]"),
    };
    if (item) {
      unwrap(
        await api.PUT("/brands/{brand}/menu/items/{item}", { params: { path: { brand, item } }, body }),
      );
    } else {
      unwrap(await api.POST("/brands/{brand}/menu/items", { params: { path: { brand } }, body }));
    }
    revalidatePath("/", "layout");
    redirect(`/${brand}/menu`);
  });
}

export async function deleteItem(brand: string, item: string): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    unwrap(await api.DELETE("/brands/{brand}/menu/items/{item}", { params: { path: { brand, item } } }));
    revalidatePath("/", "layout");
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
