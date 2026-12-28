import { getTranslations } from "next-intl/server";

import { titled } from "@/lib/page-title";
import { shopUrl } from "@/lib/shop-url";

export const generateMetadata = titled("LocationNav.overview");

export default async function LocationPage({ params }: PageProps<"/[locale]/app/[brand]/[location]">) {
  const [{ brand, location }, t] = await Promise.all([params, getTranslations("LocationHome")]);
  const links = [
    { label: t("guestMenu"), url: shopUrl(brand, `/${location}/menu`) },
    { label: t("guestBooking"), url: shopUrl(brand, `/${location}/book`) },
  ];

  return (
    <div className="flex flex-col gap-2">
      <h1 className="text-2xl font-semibold tracking-tight">{t("title")}</h1>
      {links.map(({ label, url }) => (
        <p key={url} className="text-muted-foreground">
          {label}{" "}
          <a href={url} target="_blank" rel="noreferrer" className="text-foreground underline underline-offset-4">
            {url}
          </a>
        </p>
      ))}
    </div>
  );
}
