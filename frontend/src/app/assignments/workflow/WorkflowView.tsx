"use client";

import type { Dictionary } from "@/i18n/dictionaries";
import { InboxList } from "../../tasks/TasksView";
import { AssignmentsFrame, type PageProps } from "../shared";

// معاملات سير العمل التي تنتظرك (مراجعة الطلبات، كتب الشكر…) داخل «المهام»، بالقائمة نفسها التي كانت في «مهامي».
export default function WorkflowView(props: PageProps & { dictionary: Pick<Dictionary, "inbox" | "myRequests"> }) {
  return (
    <AssignmentsFrame {...props} crumb={props.dictionary.assignments.tabs.workflow}>
      <InboxList content={props.dictionary.inbox} locale={props.locale} title={props.dictionary.assignments.tabs.workflow} />
    </AssignmentsFrame>
  );
}
