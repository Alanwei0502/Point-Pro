import type { components } from "@/lib/api/schema";

type StaffCall = components["schemas"]["StaffCall"];
type Floor = {
  tables: { name: string; visitId?: string }[];
  visits: { id: string; calls: StaffCall[] }[];
};

export type WaitingCall = StaffCall & { visitId: string; tables: string[] };

// 整家門市正在等店員的客人，等最久的排前面。
export function waitingCalls({ tables, visits }: Floor): WaitingCall[] {
  return visits
    .flatMap((v) =>
      v.calls.map((c) => ({
        ...c,
        visitId: v.id,
        tables: tables.filter((table) => table.visitId === v.id).map((table) => table.name),
      })),
    )
    .sort((a, b) => Date.parse(a.calledAt) - Date.parse(b.calledAt));
}
