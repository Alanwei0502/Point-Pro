"use server";

import type { ActionState } from "@/lib/action-state";
import { save, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import { sessionApi } from "@/lib/auth/session";

export async function addPrinter(
  brand: string,
  location: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    const { url } = unwrap(
      await api.POST("/brands/{brand}/locations/{location}/printers", {
        params: { path: { brand, location } },
        body: { name: text(form, "name") },
      }),
    );
    return { link: url };
  });
}

export async function updatePrinter(
  brand: string,
  location: string,
  printer: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/printers/{printer}", {
        params: { path: { brand, location, printer } },
        body: { name: text(form, "name"), substituteId: text(form, "substituteId") || undefined },
      }),
    );
  });
}

export async function removePrinter(brand: string, location: string, printer: string): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.DELETE("/brands/{brand}/locations/{location}/printers/{printer}", {
        params: { path: { brand, location, printer } },
      }),
    );
  });
}

export async function printTestPage(brand: string, location: string, printer: string): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/printers/{printer}/test", {
        params: { path: { brand, location, printer } },
      }),
    );
  });
}
