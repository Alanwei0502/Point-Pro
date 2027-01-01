"use client";

import { useTranslations } from "next-intl";
import type { ReactNode } from "react";

import { Field, nameInput } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { type GroupDraft, newOption, type OptionDraft } from "@/lib/option-groups";

// 編輯一個選項群組：名稱、最少與最多選幾個、選項。餐點表單與常用選項群組共用。
export function GroupEditor({
  group,
  onChange,
  onRemove,
  children,
}: {
  group: GroupDraft;
  onChange: (group: GroupDraft) => void;
  onRemove?: () => void;
  // 放在「新增選項」旁邊的其他操作。
  children?: ReactNode;
}) {
  const t = useTranslations("Menu");
  const patch = (change: Partial<GroupDraft>) => onChange({ ...group, ...change });
  const patchOption = (key: string, change: Partial<OptionDraft>) =>
    patch({ options: group.options.map((o) => (o.key === key ? { ...o, ...change } : o)) });

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-end gap-3">
        <Field
          id={`${group.key}-name`}
          name=""
          label={t("groupName")}
          value={group.name}
          onChange={(e) => patch({ name: e.target.value })}
          {...nameInput}
        />
        <Field
          id={`${group.key}-min`}
          name=""
          label={t("minSelect")}
          type="number"
          min={0}
          max={group.maxSelect}
          required
          className="w-20"
          value={group.minSelect}
          onChange={(e) => patch({ minSelect: e.target.valueAsNumber || 0 })}
        />
        <Field
          id={`${group.key}-max`}
          name=""
          label={t("maxSelect")}
          type="number"
          min={1}
          max={group.options.length}
          required
          className="w-20"
          value={group.maxSelect}
          onChange={(e) => patch({ maxSelect: e.target.valueAsNumber || 0 })}
        />
        {onRemove && (
          <Button type="button" variant="ghost" size="sm" onClick={onRemove}>
            {t("removeGroup")}
          </Button>
        )}
      </div>
      {group.options.map((o) => (
        <div key={o.key} className="flex items-center gap-2">
          <Input
            aria-label={t("optionName")}
            placeholder={t("optionName")}
            value={o.name}
            onChange={(e) => patchOption(o.key, { name: e.target.value })}
            {...nameInput}
          />
          <label className="flex items-center gap-2 text-sm whitespace-nowrap text-muted-foreground">
            {t("priceDelta")}
            <Input
              type="number"
              min={0}
              max={1000000}
              required
              className="w-24 text-foreground"
              value={o.priceDelta}
              onChange={(e) => patchOption(o.key, { priceDelta: e.target.valueAsNumber || 0 })}
            />
          </label>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={group.options.length === 1}
            onClick={() => patch({ options: group.options.filter((x) => x.key !== o.key) })}
          >
            {t("removeOption")}
          </Button>
        </div>
      ))}
      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => patch({ options: [...group.options, newOption()] })}
        >
          {t("addOption")}
        </Button>
        {children}
      </div>
    </div>
  );
}
