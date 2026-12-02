// Numbers shown with Western digits and grouping, as on the college's documents (85,000).
const NUMBER = new Intl.NumberFormat("en-US", { maximumFractionDigits: 3 });
const MONEY = new Intl.NumberFormat("en-US", { minimumFractionDigits: 0, maximumFractionDigits: 2 });

export const qty = (value: string | number | null | undefined) =>
  value === null || value === undefined || value === "" ? "—" : NUMBER.format(Number(value));

export const money = (value: string | number | null | undefined) =>
  value === null || value === undefined || value === "" ? "—" : MONEY.format(Number(value));

export const docTone = (state: string): "green" | "gold" | "red" =>
  state === "APPROVED" ? "green" : state === "CANCELLED" ? "red" : "gold";

export const orderTone = (state: string): "green" | "gold" | "red" | "gray" =>
  state === "APPROVED" ? "green" : state === "CANCELLED" ? "red" : state === "CLOSED" ? "gray" : "gold";

export const requestTone = (state: string): "green" | "gold" | "red" | "gray" | "blue" =>
  state === "APPROVED" ? "green" : state === "ORDERED" ? "blue" : state === "REJECTED" ? "red" : state === "WITHDRAWN" ? "gray" : "gold";
