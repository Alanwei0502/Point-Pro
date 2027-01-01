import { getFormatter, getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";

import { FormDialog } from "@/components/forms/form-dialog";
import { OneTimeLinkDialog } from "@/components/forms/one-time-link-dialog";
import { Badge } from "@/components/ui/badge";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { load } from "@/lib/api/load";
import { sessionApi } from "@/lib/auth/session";
import { getBrand } from "@/lib/brand";
import { titled } from "@/lib/page-title";

import { invite, removeMember, revokeInvitation, updateMember } from "./actions";
import { MemberFields } from "./member-fields";

export const generateMetadata = titled("Members.title");

export default async function MembersPage({ params }: PageProps<"/[locale]/app/[brand]/members">) {
  const { brand: slug } = await params;
  const brand = await getBrand(slug);
  if (brand.role !== "admin") {
    notFound();
  }
  const api = await sessionApi();
  const path = { params: { path: { brand: slug } } };
  const [members, invitations, t, format] = await Promise.all([
    load(api.GET("/brands/{brand}/members", path)),
    load(api.GET("/brands/{brand}/invitations", path)),
    getTranslations(),
    getFormatter(),
  ]);

  const names = new Map(brand.locations.map((l) => [l.slug, l.name]));
  const locationText = (m: { role: string; locations: string[] }) =>
    m.role === "admin"
      ? t("Members.allLocations")
      : format.list(m.locations.map((l) => names.get(l) ?? l)) || t("Members.noLocations");

  return (
    <div className="flex flex-col gap-10">
      <section className="flex flex-col gap-6">
        <div className="flex items-center justify-between">
          <h1 className="text-2xl font-semibold tracking-tight">{t("Members.title")}</h1>
          <OneTimeLinkDialog
            trigger={t("Members.invite")}
            submit={t("Members.createLink")}
            linkTitle={t("Members.linkTitle")}
            linkHint={t("Members.linkHint")}
            action={invite.bind(null, slug)}
          >
            <MemberFields locations={brand.locations} />
          </OneTimeLinkDialog>
        </div>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t("Members.name")}</TableHead>
              <TableHead>{t("Members.role")}</TableHead>
              <TableHead>{t("Members.locations")}</TableHead>
              <TableHead>
                <span className="sr-only">{t("Common.actions")}</span>
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {members.map((m) => (
              <TableRow key={m.id}>
                <TableCell className="font-medium">
                  {m.displayName} {m.isMe && <Badge variant="secondary">{t("Members.me")}</Badge>}
                </TableCell>
                <TableCell>{t(`Role.${m.role}`)}</TableCell>
                <TableCell className="whitespace-normal">{locationText(m)}</TableCell>
                <TableCell className="text-right">
                  <FormDialog
                    trigger={t("Common.edit")}
                    triggerProps={{ variant: "ghost", size: "sm" }}
                    title={t("Members.edit")}
                    submit={t("Common.save")}
                    subject={m.displayName}
                    action={updateMember.bind(null, slug, m.id)}
                  >
                    <MemberFields locations={brand.locations} initial={m} />
                  </FormDialog>
                  <FormDialog
                    trigger={t("Members.remove")}
                    triggerProps={{ variant: "ghost", size: "sm" }}
                    title={t("Members.remove")}
                    submit={t("Members.remove")}
                    submitProps={{ variant: "destructive" }}
                    subject={m.displayName}
                    action={removeMember.bind(null, slug, m.id)}
                  >
                    <p className="text-sm">{t("Members.removeConfirm", { name: m.displayName })}</p>
                  </FormDialog>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </section>

      {invitations.length > 0 && (
        <section className="flex flex-col gap-4">
          <h2 className="text-lg font-semibold">{t("Members.pending")}</h2>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("Members.name")}</TableHead>
                <TableHead>{t("Members.role")}</TableHead>
                <TableHead>{t("Members.locations")}</TableHead>
                <TableHead>{t("Members.expiresAt")}</TableHead>
                <TableHead>
                  <span className="sr-only">{t("Common.actions")}</span>
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {invitations.map((i) => (
                <TableRow key={i.id}>
                  <TableCell className="font-medium">{i.displayName}</TableCell>
                  <TableCell>{t(`Role.${i.role}`)}</TableCell>
                  <TableCell className="whitespace-normal">{locationText(i)}</TableCell>
                  <TableCell>{format.dateTime(new Date(i.expiresAt), { dateStyle: "medium", timeStyle: "short" })}</TableCell>
                  <TableCell className="text-right">
                    <FormDialog
                      trigger={t("Members.revoke")}
                      triggerProps={{ variant: "ghost", size: "sm" }}
                      title={t("Members.revoke")}
                      submit={t("Members.revoke")}
                      submitProps={{ variant: "destructive" }}
                      subject={i.displayName}
                      action={revokeInvitation.bind(null, slug, i.id)}
                    >
                      <p className="text-sm">{t("Members.revokeConfirm", { name: i.displayName })}</p>
                    </FormDialog>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </section>
      )}
    </div>
  );
}
