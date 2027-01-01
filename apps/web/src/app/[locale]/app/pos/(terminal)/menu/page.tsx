import { AvailabilityView } from "@/features/availability/view";
import { PauseDialog } from "@/features/pause/pause-dialog";
import { titled } from "@/lib/page-title";
import { getTerminal } from "@/lib/pos";

export const generateMetadata = titled("LocationNav.menu");

export default async function PosMenuPage() {
  const { brand, location, orderingPause } = await getTerminal();
  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      {!orderingPause && (
        <div className="self-end">
          <PauseDialog brand={brand.slug} location={location.slug} />
        </div>
      )}
      <AvailabilityView via="operator" brand={brand.slug} location={location.slug} />
    </div>
  );
}
