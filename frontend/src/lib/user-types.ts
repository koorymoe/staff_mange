import { BriefcaseBusiness, GraduationCap, Presentation, Telescope, UserRound, type LucideIcon } from "lucide-react";

export type UserTypeCode = "teaching_staff" | "employee" | "student" | "other";

export const availableLoginRoles = ["student", "teaching_staff", "employee"] as const satisfies readonly UserTypeCode[];

export type AvailableLoginRole = (typeof availableLoginRoles)[number];

export const loginRoles = [...availableLoginRoles, "researcher", "visitor"] as const;

export type LoginRole = (typeof loginRoles)[number];

export function isAvailableLoginRole(role: LoginRole): role is AvailableLoginRole {
  return (availableLoginRoles as readonly LoginRole[]).includes(role);
}

export const loginRoleIcons: Record<LoginRole, LucideIcon> = {
  student: GraduationCap,
  teaching_staff: Presentation,
  employee: BriefcaseBusiness,
  researcher: Telescope,
  visitor: UserRound,
};

export const loginRoleInputs: Record<AvailableLoginRole, "text" | "email"> = {
  student: "text",
  teaching_staff: "text",  // الرقم الوظيفي أو البريد، مثل الموظف
  employee: "text",
};

export const LOGIN_ROLE_KEY = "asbat.login-role";

/** نوع المستخدم الذي تفتح عليه صفحة الدخول: آخر نوع دخل به، وإلا «موظف». */
export function savedLoginRole(value: string | null): LoginRole {
  return (loginRoles as readonly string[]).includes(value ?? "") ? (value as LoginRole) : "employee";
}
