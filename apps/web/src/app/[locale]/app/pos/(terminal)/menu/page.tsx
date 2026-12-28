import { AvailabilityView } from "@/features/availability/view";
import { getTerminal } from "@/lib/pos";

export default async function PosMenuPage() {
  const { brand, location } = await getTerminal();
  return <AvailabilityView via="operator" brand={brand.slug} location={location.slug} />;
}
