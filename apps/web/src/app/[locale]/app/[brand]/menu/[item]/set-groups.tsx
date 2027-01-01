"use client";

import { useTranslations } from "next-intl";
import { useState } from "react";

import { Field, nameInput } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import type { components } from "@/lib/api/schema";
import { editSetGroup, newSetChoice, newSetGroup, type SetChoiceDraft, type SetGroupDraft, setGroupContent } from "@/lib/set-groups";

export type SetCandidate = { id: string; name: string };

// 編輯套餐：分成幾組、每一組可以選哪些餐點、要選幾個、要加多少錢。
export function SetGroups({ initial, candidates }: { initial: components["schemas"]["MenuSetGroup"][]; candidates: SetCandidate[] }) {
  const t = useTranslations("Menu");
  const [groups, setGroups] = useState<SetGroupDraft[]>(() => (initial.length > 0 ? initial.map(editSetGroup) : [newSetGroup()]));
  const patch = (key: string, change: Partial<SetGroupDraft>) =>
    setGroups((all) => all.map((g) => (g.key === key ? { ...g, ...change } : g)));

  return (
    <fieldset className="flex flex-col gap-4">
      <legend className="mb-2 font-medium">{t("setGroups")}</legend>
      <p className="text-sm text-muted-foreground">{t("setGroupsHint")}</p>
      <input type="hidden" name="setGroups" value={JSON.stringify(groups.map(setGroupContent))} />
      {groups.map((g) => (
        <div key={g.key} role="group" aria-label={g.name || t("setGroup")} className="flex flex-col gap-3 rounded-lg border p-4">
          <div className="flex flex-wrap items-end gap-3">
            <Field
              id={`${g.key}-name`}
              name=""
              label={t("setGroupName")}
              placeholder={t("setGroupExample")}
              value={g.name}
              onChange={(e) => patch(g.key, { name: e.target.value })}
              {...nameInput}
            />
            <Field
              id={`${g.key}-count`}
              name=""
              label={t("setCount")}
              type="number"
              min={1}
              max={10}
              required
              className="w-20"
              value={g.count}
              onChange={(e) => patch(g.key, { count: e.target.valueAsNumber || 0 })}
            />
            {groups.length > 1 && (
              <Button variant="ghost" size="sm" onClick={() => setGroups((all) => all.filter((x) => x.key !== g.key))}>
                {t("removeSetGroup")}
              </Button>
            )}
          </div>
          <Choices choices={g.choices} candidates={candidates} onChange={(choices) => patch(g.key, { choices })} />
        </div>
      ))}
      <Button variant="outline" className="self-start" onClick={() => setGroups((all) => [...all, newSetGroup()])}>
        {t("addSetGroup")}
      </Button>
    </fieldset>
  );
}

function Choices({
  choices,
  candidates,
  onChange,
}: {
  choices: SetChoiceDraft[];
  candidates: SetCandidate[];
  onChange: (choices: SetChoiceDraft[]) => void;
}) {
  const t = useTranslations("Menu");
  const patch = (key: string, change: Partial<SetChoiceDraft>) =>
    onChange(choices.map((c) => (c.key === key ? { ...c, ...change } : c)));
  return (
    <>
      {choices.map((c) => (
        <div key={c.key} className="flex flex-wrap items-center gap-2">
          <NativeSelect
            aria-label={t("setChoice")}
            required
            value={c.itemId}
            onChange={(e) => patch(c.key, { itemId: e.target.value })}
          >
            <NativeSelectOption value="">{t("chooseItem")}</NativeSelectOption>
            {candidates.map((i) => (
              // 同一組不用列兩次：要選兩個一樣的，是把「選幾個」改成 2。
              <NativeSelectOption key={i.id} value={i.id} disabled={choices.some((x) => x !== c && x.itemId === i.id)}>
                {i.name}
              </NativeSelectOption>
            ))}
          </NativeSelect>
          <label className="flex items-center gap-2 text-sm whitespace-nowrap text-muted-foreground">
            {t("priceDelta")}
            <Input
              type="number"
              min={0}
              max={1000000}
              required
              className="w-24 text-foreground"
              value={c.priceDelta}
              onChange={(e) => patch(c.key, { priceDelta: e.target.valueAsNumber || 0 })}
            />
          </label>
          <Button
            variant="ghost"
            size="sm"
            disabled={choices.length === 1}
            onClick={() => onChange(choices.filter((x) => x.key !== c.key))}
          >
            {t("removeSetChoice")}
          </Button>
        </div>
      ))}
      <Button variant="outline" size="sm" className="self-start" onClick={() => onChange([...choices, newSetChoice()])}>
        {t("addSetChoice")}
      </Button>
    </>
  );
}
