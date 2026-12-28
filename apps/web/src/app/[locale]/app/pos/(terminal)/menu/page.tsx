import { AvailabilityView } from "@/features/availability/view";
import { titled } from "@/lib/page-title";
import { getTerminal } from "@/lib/pos";

export const generateMetadata = titled("LocationNav.menu");

export default async function PosMenuPage() {
  const { brand, location } = await getTerminal();
  return <AvailabilityView via="operator" brand={brand.slug} location={location.slug} />;
}
