import { cn } from "cn";
import { useFormatter, useTranslations } from "next-intl";

import { Fixtures, FloorMap, tableClass, tableNameClass, tableTextClass } from "@/components/floor-map";
import type { components } from "@/lib/api/schema";
import { clockFormat } from "@/lib/date";
import { position } from "@/lib/floor-plan";

// 在座位圖上選桌子，選到的以 table 欄位送出。有人坐的不能選，除非就是 visit 這組客人自己的桌子。
export function TablePicker({
  floor,
  chosen,
  visit,
}: {
  floor: components["schemas"]["Floor"];
  chosen: string[];
  visit?: string;
}) {
  const t = useTranslations("Floor");
  const format = useFormatter();
  const clock = (iso: string) => format.dateTime(new Date(iso), { ...clockFormat, timeZone: floor.timeZone });

  return (
    // fieldset 預設不會比內容窄，不加 min-w-0 的話，手機上整頁會被座位圖撐寬。
    <fieldset className="min-w-0 lg:flex lg:min-h-0 lg:flex-1 lg:flex-col">
      <legend className="mb-1 text-base font-medium">{t("chooseTables")}</legend>
      {floor.tables.length === 0 ? (
        <p className="text-muted-foreground">{t("noTables")}</p>
      ) : (
        <FloorMap grid={floor.plan}>
          <Fixtures plan={floor.plan} />
          {floor.tables.map((table) => {
            const taken = table.visitId !== undefined && table.visitId !== visit;
            return (
              <div key={table.id} style={position(table.placement, floor.plan)} className="absolute p-0.5">
                {/* 外觀是桌子，實際上是勾選框，所以鍵盤與螢幕閱讀器都能用。 */}
                <label
                  className={cn(
                    tableClass(table.placement),
                    "cursor-pointer border-field bg-background has-checked:border-primary has-checked:bg-primary has-checked:text-primary-foreground has-focus-visible:ring-3 has-focus-visible:ring-ring/50 has-disabled:cursor-not-allowed has-disabled:opacity-50",
                  )}
                >
                  <input
                    type="checkbox"
                    name="table"
                    value={table.id}
                    defaultChecked={chosen.includes(table.id) && !taken}
                    disabled={taken}
                    className="sr-only"
                  />
                  <span className={tableNameClass}>{table.name}</span>
                  <span className={tableTextClass}>{taken ? t("occupied") : t("capacity", { count: table.capacity })}</span>
                  {table.nextReservationAt && !taken && (
                    <span className={tableTextClass}>{t("reservedShort", { at: clock(table.nextReservationAt) })}</span>
                  )}
                </label>
              </div>
            );
          })}
        </FloorMap>
      )}
    </fieldset>
  );
}
