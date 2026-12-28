import { PageSkeleton } from "@/components/page-skeleton";

export default function Loading() {
  return (
    <main className="mx-auto w-full max-w-3xl px-4 py-10">
      <PageSkeleton />
    </main>
  );
}
