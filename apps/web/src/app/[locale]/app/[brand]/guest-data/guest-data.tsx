"use client";

import { useFormatter, useTranslations } from "next-intl";
import { type FormEvent, useState, useTransition } from "react";

import { FormError } from "@/components/forms/action-form";
import { Field } from "@/components/forms/field";
import { FormDialog } from "@/components/forms/form-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { replyOf } from "@/lib/reply";

import { eraseGuestData, type GuestRecord, searchGuestData } from "./actions";

type Result = { phone: string; records: GuestRecord[] };

// 用電話找出一位顧客的資料，確認之後刪除。
export function GuestData({ brand }: { brand: string }) {
  const t = useTranslations("GuestData");
  const [result, setResult] = useState<Result>();
  const [erased, setErased] = useState<number>();
  const [error, setError] = useState<string>();
  const [searching, startSearch] = useTransition();

  function search(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const phone = String(new FormData(event.currentTarget).get("phone")).trim();
    startSearch(async () => {
      const reply = await replyOf(searchGuestData(brand, phone));
      setErased(undefined);
      setError(reply.error);
      // 失敗時不留著上一位的資料，才不會誤以為是這支電話的。
      setResult(!reply.error && "records" in reply ? { phone, records: reply.records } : undefined);
    });
  }

  // 刪除的是搜尋時的電話，不是輸入框裡可能已經改掉的。
  const erase = async ({ phone }: Result) => {
    const state = await eraseGuestData(brand, phone);
    if (!state.error) {
      setResult(undefined);
      setErased(Number(state.data?.count));
    }
    return state;
  };

  return (
    <>
      <form role="search" method="post" onSubmit={search} className="flex max-w-sm items-end gap-2">
        <div className="flex-1">
          <Field name="phone" label={t("phone")} type="tel" autoComplete="off" pattern="[0-9+\(\) \-]{6,20}" required />
        </div>
        <Button type="submit" variant="outline" disabled={searching} focusableWhenDisabled aria-busy={searching}>
          {t("search")}
        </Button>
      </form>
      <FormError code={error} />
      <p role="status" className="text-sm empty:sr-only">
        {erased !== undefined && t("erased", { count: erased })}
        {result && (result.records.length === 0 ? t("none") : t("found", { count: result.records.length }))}
      </p>
      {result && result.records.length > 0 && (
        <>
          <Records records={result.records} />
          {result.records.some((r) => r.active) ? (
            <p className="text-sm">{t("activeHint")}</p>
          ) : (
            <div>
              <FormDialog
                trigger={t("erase")}
                triggerProps={{ variant: "destructive" }}
                title={t("erase")}
                submit={t("erase")}
                submitProps={{ variant: "destructive" }}
                action={() => erase(result)}
              >
                <p className="text-sm">{t("eraseConfirm", { count: result.records.length })}</p>
              </FormDialog>
            </div>
          )}
        </>
      )}
    </>
  );
}

function Records({ records }: { records: GuestRecord[] }) {
  const t = useTranslations("GuestData");
  const format = useFormatter();
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{t("kind")}</TableHead>
          <TableHead>{t("at")}</TableHead>
          <TableHead>{t("name")}</TableHead>
          <TableHead>{t("contact")}</TableHead>
          <TableHead>{t("note")}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {records.map((r, i) => (
          <TableRow key={i}>
            <TableCell>
              <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
                {r.locationName} {t(r.kind)}
                {r.orderNumber !== undefined && <span>{t("order", { number: r.orderNumber })}</span>}
                {r.active && <Badge>{t("active")}</Badge>}
              </span>
            </TableCell>
            <TableCell>
              {format.dateTime(new Date(r.at), { dateStyle: "medium", timeStyle: "short", timeZone: r.timeZone })}
            </TableCell>
            <TableCell>{r.name}</TableCell>
            <TableCell>
              <span className="block">{r.phone}</span>
              {r.email && <span className="block text-muted-foreground">{r.email}</span>}
            </TableCell>
            <TableCell className="whitespace-normal">{r.note}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}
