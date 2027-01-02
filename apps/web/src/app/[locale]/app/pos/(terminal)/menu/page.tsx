import { AvailabilityView } from "@/features/availability/view";
import { PauseDialog } from "@/features/pause/pause-dialog";
import { titled } from "@/lib/page-title";
import { getTerminal } from "@/lib/pos";

export const generateMetadata = titled("LocationNav.menu");

export default async function PosMenuPage() {
  const { brand, location, orderingPause } = await getTerminal();
  return (
    <AvailabilityView
      via="operator"
      brand={brand.slug}
      location={location.slug}
      action={!orderingPause && <PauseDialog brand={brand.slug} location={location.slug} />}
    />
  );
}
