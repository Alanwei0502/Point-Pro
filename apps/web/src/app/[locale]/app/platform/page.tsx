import { getFormatter, getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";

import { AccountMenu } from "@/components/account-menu";
import { FormDialog } from "@/components/forms/form-dialog";
import { Badge } from "@/components/ui/badge";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { load } from "@/lib/api/load";
import { sessionApi } from "@/lib/auth/session";
import { getMe } from "@/lib/brand";
import { titled } from "@/lib/page-title";

import { setSuspended } from "./actions";

export const generateMetadata = titled("Platform.title");

// 平台管理者：所有品牌的列表，可以停用與重新啟用。
export default async function PlatformPage() {
  if (!(await getMe()).platformAdmin) {
    notFound();
  }
  const api = await sessionApi();
  const [brands, t, common, format] = await Promise.all([
    load(api.GET("/platform/brands")),
    getTranslations("Platform"),
    getTranslations("Common"),
    getFormatter(),
  ]);

  return (
    <main className="mx-auto flex w-full max-w-6xl flex-1 flex-col gap-6 px-4 py-10">
      <header className="flex items-center justify-between gap-4">
        <h1 className="text-2xl font-semibold tracking-tight">{t("title")}</h1>
        <AccountMenu />
      </header>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t("brand")}</TableHead>
            <TableHead>{t("locations")}</TableHead>
            <TableHead>{t("createdAt")}</TableHead>
            <TableHead>{t("status")}</TableHead>
            <TableHead>
                <span className="sr-only">{common("actions")}</span>
              </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {brands.map((b) => {
            const action = b.suspended ? t("resume") : t("suspend");
            return (
              <TableRow key={b.slug}>
                <TableCell>
                  <p className="font-medium">{b.name}</p>
                  <p className="text-sm text-muted-foreground">{b.slug}</p>
                </TableCell>
                <TableCell>{format.number(b.locationCount)}</TableCell>
                <TableCell>{format.dateTime(new Date(b.createdAt), { dateStyle: "medium" })}</TableCell>
                <TableCell>
                  <Badge variant={b.suspended ? "destructive" : "secondary"}>
                    {b.suspended ? t("suspended") : t("active")}
                  </Badge>
                </TableCell>
                <TableCell className="text-right">
                  <FormDialog
                    trigger={action}
                    triggerProps={{ variant: "outline", size: "sm", "aria-label": `${action} ${b.name}` }}
                    title={`${action} ${b.name}`}
                    submit={action}
                    submitProps={{ variant: b.suspended ? "default" : "destructive" }}
                    action={setSuspended.bind(null, b.slug, !b.suspended)}
                  >
                    <p className="text-sm">{b.suspended ? t("resumeConfirm") : t("suspendConfirm")}</p>
                  </FormDialog>
                </TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
    </main>
  );
}
