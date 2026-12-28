"use client";

import { useState } from "react";

import { copyGroup, groupContent, newGroup, type OptionGroupContent } from "@/lib/option-groups";

import { GroupEditor } from "../group-editor";

// 對話框裡的表單內容。沒有給 initial 就是新增。
export function PresetFields({ initial }: { initial?: OptionGroupContent }) {
  const [group, setGroup] = useState(() => (initial ? copyGroup(initial) : newGroup()));
  return (
    <>
      <input type="hidden" name="group" value={JSON.stringify(groupContent(group))} />
      <GroupEditor group={group} onChange={setGroup} />
    </>
  );
}
