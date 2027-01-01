import { getFormatter, getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";

import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { load } from "@/lib/api/load";
import { sessionApi } from "@/lib/auth/session";
import { getBrand } from "@/lib/brand";
import { twd } from "@/lib/money";
import { titled } from "@/lib/page-title";

export const generateMetadata = titled("Activity.title");

export default async function ActivityPage({ params }: PageProps<"/[locale]/app/[brand]/activity">) {
  const { brand: slug } = await params;
  const brand = await getBrand(slug);
  if (brand.role !== "admin") {
    notFound();
  }
  const api = await sessionApi();
  const [logs, t, format] = await Promise.all([
    load(api.GET("/brands/{brand}/audit-logs", { params: { path: { brand: slug } } })),
    getTranslations(),
    getFormatter(),
  ]);

  // detail 裡的角色是代碼，換成目前語系的名稱；其他值是當時的文字，直接顯示。
  const roleNames: Record<string, string> = {
    admin: t("Role.admin"),
    manager: t("Role.manager"),
    staff: t("Role.staff"),
  };
  const describe = ({ action, detail }: (typeof logs)[number]) => {
    const key = `Activity.action.${action}` as "Activity.action.member_joined";
    if (!t.has(key)) {
      return action; // 後端先上線了新的操作，前端還沒有對應的文字。
    }
    const isRole = action === "member_role_changed";
    const text = (value: string | undefined, role: boolean) =>
      (role && value ? roleNames[value] : value) || t("Members.noLocations");
    return t(key, {
      member: detail.member ?? "",
      device: detail.device ?? "",
      location: detail.location ?? "",
      item: detail.item ?? "",
      quantity: detail.quantity ?? "",
      order: detail.order ?? "",
      subject: detail.subject ?? "",
      approver: detail.approver ?? "",
      channel: detail.channel ?? "",
      receivedAt: detail.receivedAt ?? "",
      total: format.number(Number(detail.total ?? 0), twd),
      role: text(detail.role, true),
      from: text(detail.from, isRole),
      to: text(detail.to, isRole),
    });
  };

  return (
    <div className="flex flex-col gap-6">
      <h1 className="text-2xl font-semibold tracking-tight">{t("Activity.title")}</h1>
      {logs.length === 0 ? (
        <p className="text-muted-foreground">{t("Activity.empty")}</p>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t("Activity.at")}</TableHead>
              <TableHead>{t("Activity.actor")}</TableHead>
              <TableHead>{t("Activity.what")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {logs.map((log) => (
              <TableRow key={log.id}>
                <TableCell>{format.dateTime(new Date(log.at), { dateStyle: "medium", timeStyle: "medium" })}</TableCell>
                <TableCell>{log.actor}</TableCell>
                <TableCell className="whitespace-normal">{describe(log)}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </div>
  );
}
