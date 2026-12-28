import { AvailabilityView } from "@/features/availability/view";

export default async function LocationMenuPage({
  params,
}: PageProps<"/[locale]/app/[brand]/[location]/menu">) {
  const { brand, location } = await params;
  return <AvailabilityView via="session" brand={brand} location={location} />;
}
