import { getTranslations } from "next-intl/server";

import { Field, nameInput, slugInput } from "@/components/forms/field";
import { FormDialog } from "@/components/forms/form-dialog";
import { Link } from "@/components/link";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { getBrand } from "@/lib/brand";
import { titled } from "@/lib/page-title";

import { createLocation, renameLocation } from "./actions";

export const generateMetadata = titled("Locations.title");

export default async function LocationsPage({ params }: PageProps<"/[locale]/app/[brand]">) {
  const { brand: slug } = await params;
  const [brand, t, common] = await Promise.all([getBrand(slug), getTranslations("Locations"), getTranslations("Common")]);
  const isAdmin = brand.role === "admin";

  return (
    <div className="flex flex-col gap-6">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-semibold tracking-tight">{t("title")}</h1>
        {isAdmin && (
          <FormDialog trigger={t("add")} title={t("add")} submit={t("add")} action={createLocation.bind(null, slug)}>
            <Field name="name" label={t("name")} {...nameInput} />
            <Field name="slug" label={t("slug")} hint={t("slugHint")} {...slugInput} />
          </FormDialog>
        )}
      </div>
      {brand.locations.length === 0 ? (
        <p className="text-muted-foreground">{t("empty")}</p>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t("name")}</TableHead>
              <TableHead>{t("slug")}</TableHead>
              <TableHead>
                <span className="sr-only">{common("actions")}</span>
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {brand.locations.map((l) => (
              <TableRow key={l.slug}>
                <TableCell>
                  <Link href={`/${slug}/${l.slug}`} className="font-medium underline-offset-4 hover:underline">
                    {l.name}
                  </Link>
                </TableCell>
                <TableCell className="font-mono text-muted-foreground">{l.slug}</TableCell>
                <TableCell className="text-right">
                  {isAdmin && (
                    <FormDialog
                      trigger={t("rename")}
                      triggerProps={{ variant: "ghost", size: "sm" }}
                      title={t("rename")}
                      submit={t("save")}
                      subject={l.name}
                      action={renameLocation.bind(null, slug, l.slug)}
                    >
                      <Field name="name" label={t("name")} defaultValue={l.name} {...nameInput} />
                    </FormDialog>
                  )}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </div>
  );
}
