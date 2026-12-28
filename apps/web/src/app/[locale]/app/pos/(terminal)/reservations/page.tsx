import { ReservationsView } from "@/features/reservations/view";
import { getTerminal } from "@/lib/pos";

export default async function PosReservationsPage({ searchParams }: PageProps<"/[locale]/app/pos/reservations">) {
  const [{ brand, location }, { date }] = await Promise.all([getTerminal(), searchParams]);
  return (
    <ReservationsView
      via="operator"
      brand={brand.slug}
      location={location.slug}
      date={date}
      href="/pos/reservations"
    />
  );
}
