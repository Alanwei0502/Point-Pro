import { ReservationsView } from "@/features/reservations/view";
import { titled } from "@/lib/page-title";

export const generateMetadata = titled("LocationNav.reservations");

export default async function ReservationsPage({
  params,
  searchParams,
}: PageProps<"/[locale]/app/[brand]/[location]/reservations">) {
  const [{ brand, location }, { date }] = await Promise.all([params, searchParams]);
  return (
    <ReservationsView
      via="session"
      brand={brand}
      location={location}
      date={date}
      href={`/${brand}/${location}/reservations`}
    />
  );
}
