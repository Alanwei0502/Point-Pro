"use client";

import { ErrorMessage } from "@/components/error-message";

export default function ErrorPage({ retry }: { retry: () => void }) {
  return <ErrorMessage retry={retry} />;
}
