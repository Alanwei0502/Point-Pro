import { AvailabilityView } from "@/features/availability/view";
import { titled } from "@/lib/page-title";

export const generateMetadata = titled("LocationNav.menu");

export default async function LocationMenuPage({
  params,
}: PageProps<"/[locale]/app/[brand]/[location]/menu">) {
  const { brand, location } = await params;
  return <AvailabilityView via="session" brand={brand} location={location} />;
}
