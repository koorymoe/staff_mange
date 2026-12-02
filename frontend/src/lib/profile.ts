import { api } from "./api.ts";

const BASE = "/api/profile";

export const GENDERS = ["MALE", "FEMALE"] as const;
export const MARITAL = ["SINGLE", "MARRIED", "DIVORCED", "WIDOWED"] as const;
export const RELATIONSHIPS = ["SPOUSE", "PARENT", "CHILD", "SIBLING", "RELATIVE", "FRIEND", "OTHER"] as const;

type Named = { id: number; name_ar: string; name_en: string } | null;

export type EmergencyContact = {
  id: number;
  name: string;
  relationship: (typeof RELATIONSHIPS)[number];
  relationship_label: string;
  phone: string;
  secondary_phone: string;
  is_primary: boolean;
  is_active: boolean;
};

export type Address = {
  country: Named;
  administrative_division: Named;
  locality: Named;
  street: string;
  alley: string;
  house_number: string;
  building_number: string;
  additional_details: string;
  path: NonNullable<Named>[];
};

export type PersonalProfile = {
  gender: (typeof GENDERS)[number] | "";
  gender_label: string;
  marital_status: (typeof MARITAL)[number] | "";
  marital_status_label: string;
  nationality: Named;
  address: Address | null;
  emergency_contacts: EmergencyContact[];
  updated_at: string;
};

// معلومات التواصل (البريد ورقم الهاتف): تُرسل null إذا أخفتها السياسة، ويغيب منها الحقل المخفي
export type ContactInfo = { email?: string; phone?: string };
export type ProfileResponse = {
  profile: PersonalProfile | null; contact?: ContactInfo | null; can_edit: boolean;
  sections?: Record<string, string>; field_modes?: Record<string, string>;
};

export type AddressInput = {
  country: number | null;
  administrative_division: number | null;
  street: string;
  alley: string;
  house_number: string;
  building_number: string;
  additional_details: string;
};

export type ProfileInput = {
  gender: PersonalProfile["gender"];
  marital_status: PersonalProfile["marital_status"];
  nationality: number | null;
  address?: AddressInput;
};

export type ContactInput = Omit<EmergencyContact, "id" | "relationship_label">;

const owner = (userId: number | "me") => (userId === "me" ? `${BASE}/me/` : `${BASE}/staff/${userId}/`);

export const profileApi = {
  get: (userId: number | "me") => api.get<ProfileResponse>(owner(userId)),
  save: (userId: number | "me", input: ProfileInput) => api.put<ProfileResponse>(owner(userId), input),
  saveContact: (userId: number | "me", contact: ContactInfo) => api.put<ProfileResponse>(owner(userId), { contact }),
  addContact: (userId: number | "me", input: ContactInput) => api.post<EmergencyContact>(`${owner(userId)}emergency-contacts/`, input),
  updateContact: (userId: number | "me", id: number, input: Partial<ContactInput>) =>
    api.patch<EmergencyContact>(`${owner(userId)}emergency-contacts/${id}/`, input),
};
