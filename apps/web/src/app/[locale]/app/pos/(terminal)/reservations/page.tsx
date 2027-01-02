import { ReservationsView } from "@/features/reservations/view";
import { titled } from "@/lib/page-title";
import { getTerminal } from "@/lib/pos";

export const generateMetadata = titled("LocationNav.reservations");

export default async function PosReservationsPage({ searchParams }: PageProps<"/[locale]/app/pos/reservations">) {
  const [{ brand, location }, { date }] = await Promise.all([getTerminal(), searchParams]);
  return (
    <div data-fill="lg" className="flex flex-1 flex-col lg:min-h-0">
      <ReservationsView
        via="operator"
        brand={brand.slug}
        location={location.slug}
        date={date}
        href="/pos/reservations"
      />
    </div>
  );
}
