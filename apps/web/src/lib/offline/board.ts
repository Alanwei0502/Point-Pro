import type { components } from "../api/schema";
import { charge } from "./charge";
import type { Action, OfflineData, SavedRecord } from "./store";

type Schemas = components["schemas"];

// offline 是離線時點的，只有這些可以取消。
export type Item = Schemas["OrderItem"] & { offline?: boolean };

// 一組內用的客人，或一張外帶。
export type Party = {
  id: string;
  takeout: boolean;
  name: string; // 桌號，或取餐稱呼
  number?: number; // 外帶的號碼。離線時點的要等補傳之後才有
  partySize?: number;
  items: Item[];
  discount?: Schemas["OfflineDiscount"];
  serviceChargePercent: number;
  paid: boolean;
  split: boolean;
  charges: Schemas["Charges"];
};

export type Board = { tables: Schemas["FloorTable"][]; parties: Map<string, Party> };

type Open = Omit<Party, "charges" | "name"> & { name?: string };

// 目前的桌況：最後一次存下的資料，加上還沒反映在裡面的紀錄。
// 上傳成功卻沒收到回應時，資料裡可能已經有了，所以同一個識別碼只加一次。
export function boardOf(data: OfflineData, records: SavedRecord[]): Board {
  const tables = data.tables.map((table) => ({ ...table }));
  const parties = new Map<string, Open>();
  for (const v of data.visits) {
    parties.set(v.id, { ...v, takeout: false, items: v.items.map((i) => ({ ...i })) });
  }
  for (const o of data.takeouts) {
    parties.set(o.id, {
      id: o.id, takeout: true, name: o.customerName, number: o.number, items: o.items.map((i) => ({ ...i })),
      discount: o.discount, serviceChargePercent: 0, paid: false, split: false,
    });
  }
  for (const record of records) {
    if (record.status !== "refused") {
      apply(record, tables, parties);
    }
  }
  return {
    tables,
    parties: new Map(
      [...parties].map(([id, p]): [string, Party] => [
        id,
        {
          ...p,
          name: p.name ?? tables.filter((table) => table.visitId === id).map((table) => table.name).join("、"),
          charges: charge(p.items, p.discount, p.serviceChargePercent),
        },
      ]),
    ),
  };
}

function apply(record: Action, tables: Schemas["FloorTable"][], parties: Map<string, Open>) {
  const { id, seat, order, cancel, pay, close } = record;
  if (seat && !parties.has(id)) {
    parties.set(id, {
      id, takeout: false, partySize: seat.partySize, serviceChargePercent: seat.serviceChargePercent, items: [], paid: false, split: false,
    });
    for (const table of tables) {
      if (seat.tableIds.includes(table.id) && !table.visitId) {
        table.visitId = id;
      }
    }
  }
  if (order) {
    if (order.customerName !== undefined && !parties.has(id)) {
      parties.set(id, { id, takeout: true, name: order.customerName, serviceChargePercent: 0, items: [], paid: false, split: false });
    }
    const items = parties.get(order.visitId ?? id)?.items;
    for (const line of order.lines) {
      const known = items?.find((i) => i.id === line.id);
      if (known) {
        known.offline = true;
      } else {
        items?.push(itemOf(line));
      }
    }
  }
  if (cancel) {
    const item = [...parties.values()].flatMap((p) => p.items).find((i) => i.id === cancel.lineId);
    if (item) {
      item.cancelledQuantity = Math.min(item.quantity, item.cancelledQuantity + cancel.quantity);
    }
  }
  const paid = pay && parties.get(pay.visitId ?? pay.orderId ?? "");
  if (paid) {
    paid.paid = true;
  }
  const gone = close && (close.visitId ?? close.orderId);
  if (gone) {
    parties.delete(gone);
    for (const table of tables) {
      if (table.visitId === gone) {
        table.visitId = undefined;
      }
    }
  }
}

const itemOf = (line: Schemas["OfflineLine"]): Item => ({
  id: line.id, name: line.name, options: line.options, unitPrice: line.unitPrice, note: line.note, quantity: line.quantity,
  servedQuantity: 0, cancelledQuantity: 0, version: 0, offline: true,
  parts: line.parts.map((p) => ({
    id: `${line.id}/${p.itemId}`, name: p.name, options: p.options, quantity: line.quantity, servedQuantity: 0, cancelledQuantity: 0, version: 0,
  })),
});

// 收過錢、或沒有點任何東西，才能離席。
export const canClose = (party: Party) => party.paid || party.charges.subtotal === 0;

// 這件事現在能不能做，回傳 Errors 的代碼。畫面上已經把不能做的按鈕拿掉，這裡擋的是兩個分頁同時操作。
export function refusal({ tables, parties }: Board, { seat, order, cancel, pay, close }: Action): string | undefined {
  if (seat) {
    return tables.some((table) => seat.tableIds.includes(table.id) && table.visitId) ? "table_occupied" : undefined;
  }
  if (order?.customerName !== undefined) {
    return undefined;
  }
  const party = cancel
    ? [...parties.values()].find((p) => p.items.some((i) => i.offline && i.id === cancel.lineId))
    : parties.get(order?.visitId ?? pay?.visitId ?? pay?.orderId ?? close?.visitId ?? close?.orderId ?? "");
  if (!party) {
    return "visit_ended";
  }
  if (close) {
    return canClose(party) ? undefined : "visit_unpaid";
  }
  if (party.paid) {
    return "already_paid";
  }
  if (party.split) {
    return "bill_split";
  }
  if (cancel) {
    const item = party.items.find((i) => i.id === cancel.lineId);
    return item && cancel.quantity > item.quantity - item.cancelledQuantity ? "quantity_exceeded" : undefined;
  }
  return pay && pay.total !== party.charges.total ? "total_changed" : undefined;
}
