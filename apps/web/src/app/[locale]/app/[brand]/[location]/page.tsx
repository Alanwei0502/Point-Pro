import { getTranslations } from "next-intl/server";

import { env } from "@/lib/env";

export default async function LocationPage({ params }: PageProps<"/[locale]/app/[brand]/[location]">) {
  const [{ brand, location }, t] = await Promise.all([params, getTranslations("LocationHome")]);
  const url = new URL(env.appUrl);
  url.hostname = `${brand}.${env.rootDomain}`;
  url.pathname = `/${location}/menu`;

  return (
    <div className="flex flex-col gap-2">
      <h1 className="text-2xl font-semibold tracking-tight">{t("title")}</h1>
      <p className="text-muted-foreground">
        {t("guestMenu")}{" "}
        <a href={url.href} target="_blank" rel="noreferrer" className="text-foreground underline underline-offset-4">
          {url.href}
        </a>
      </p>
    </div>
  );
}
