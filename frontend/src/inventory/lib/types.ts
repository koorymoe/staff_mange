// Shapes of what the Django API returns. Kept by hand, next to the serializers they mirror
// (backend/apps/inventory/api/serializers.py).

export type Page<T> = {
  count: number;
  next: string | null;
  previous: string | null;
  results: T[];
};

export type Category = {
  id: number;
  code: string;
  name_ar: string;
  name_en: string;
  parent: number | null;
  parent_name: string | null;
  kind: number;
  kind_name: string;
  tracking: "NONE" | "BATCH" | "SERIAL";
  tracking_display: string;
  useful_life_years: number | null;
  examples: string;
  is_active: boolean;
  is_approved: boolean;
};

export type Item = {
  id: number;
  code: string;
  name_ar: string;
  name_en: string;
  category: number;
  category_name: string;
  unit: number;
  unit_display: string;
  reorder_level: string;
  max_level: string | null;
  barcode: string | null;
  brand: string;
  model_number: string;
  average_cost: string;
  description: string;
  is_active: boolean;
  is_approved: boolean;
};

export type ItemStock = {
  item: number;
  code: string;
  stock: { warehouse: number; warehouse_name: string; on_hand: string }[];
};

export type DocumentLine = {
  id?: number;
  item: number;
  item_name?: string;
  quantity: string | null;
  unit_cost: string;
  location?: number | null;
  location_name?: string | null;
  holder?: number | null;
  to_holder?: number | null;
  condition?: "INTACT" | "DAMAGED";
  is_decrease?: boolean;
  batch_number?: string;
  expiry_date?: string | null;
  serial_numbers?: string;
  notes?: string;
};

export type DocState = "DRAFT" | "SUBMITTED" | "APPROVED" | "CANCELLED";
/** مسار الموافقات (مسارات العمل): has_workflow = للمستند مسار منشور؛ waiting = الخطوات التي ينتظرها الآن. */
export type DocApproval = {
  has_workflow: boolean;
  run: number | null;
  status?: string;
  waiting?: { step: string; status: string }[];
  can_resubmit?: boolean;
};

export type StockDocument = {
  id: number;
  doc_type: string;
  doc_type_display: string;
  number: string | null;
  date: string;
  state: DocState;
  state_display: string;
  warehouse: number;
  warehouse_name: string;
  to_warehouse: number | null;
  receipt_method: number | null;
  supplier: number | null;
  reference_number: string;
  reference_date: string | null;
  source: string;
  notes: string;
  created_by: number;
  approved_by: number | null;
  approved_at: string | null;
  reversal_of: number | null;
  lines: DocumentLine[];
  approval?: DocApproval;
};

export type Person = { id: number; name: string; username: string };

export type ReceiptMethod = {
  id: number;
  code: string;
  name_ar: string;
  requires_supplier: boolean;
  requires_reference: boolean;
  is_active: boolean;
};

export type Supplier = { id: number; code: string; name_ar: string; is_active: boolean };

export type ReorderRow = {
  item: number;
  code: string;
  name: string;
  stock: string;
  reorder_level: string;
  shortage: string;
  suggested_order: string;
};

export type ExpiringLot = {
  batch: number;
  item: number;
  item_name: string;
  batch_number: string;
  expiry_date: string;
  expired: boolean;
  quantity: string;
};

export type Warehouse = { id: number; code: string; name_ar: string; unit_name: string; is_active: boolean };

export type CountLine = {
  id: number;
  item: number;
  item_name: string;
  system_quantity: string;
  counted_quantity: string | null;
  difference: string | null;
};

export type StockCount = {
  id: number;
  warehouse: number;
  warehouse_name: string;
  date: string;
  scope: "ALL" | "CONSUMABLE" | "FIXED";
  scope_display: string;
  is_annual: boolean;
  year: number | null;
  state: "DRAFT" | "POSTED";
  state_display: string;
  notes: string;
  adjustment: number | null;
  adjustment_number: string | null;
  posted_at: string | null;
  lines: CountLine[];
};

export type PeriodClose = {
  id: number;
  warehouse: number;
  warehouse_name: string;
  closed_until: string;
  notes: string;
  created_at: string;
  reopened_at: string | null;
  reopen_reason: string;
};

export type OrderLine = {
  id: number;
  item: number;
  item_name: string;
  quantity: string;
  unit_price: string;
  received_quantity: string;
  remaining: string;
};

export type OrderReceipt = { id: number; document: number; document_number: string; is_cancelled: boolean; created_at: string };

export type PurchaseOrder = {
  id: number;
  number: string | null;
  date: string;
  expected_date: string | null;
  supplier: number;
  supplier_name: string;
  warehouse: number;
  warehouse_name: string;
  receipt_method: number;
  state: "DRAFT" | "APPROVED" | "CLOSED" | "CANCELLED";
  state_display: string;
  notes: string;
  closed_at: string | null;
  close_reason: string;
  lines: OrderLine[];
  receipts: OrderReceipt[];
};

export type Attachment = {
  id: number;
  document: number;
  original_name: string;
  content_type: string;
  size: number;
  note: string;
  source?: "UPLOAD" | "SCAN";
  source_details?: { pages?: number; connector?: string; dpi?: number };
  uploaded_by_name: string;
  created_at: string;
};

export type PurchaseRequestLine = {
  id: number;
  item: number | null;
  item_name: string | null;
  item_code: string | null;
  description: string;
  quantity: string;
};

export type PurchaseRequest = {
  id: number;
  warehouse: number;
  warehouse_name: string;
  reason: string;
  state: "SUBMITTED" | "APPROVED" | "REJECTED" | "ORDERED" | "WITHDRAWN";
  state_display: string;
  requested_by: number;
  requested_by_name: string;
  created_at: string;
  reviewed_by: number | null;
  reviewed_by_name: string;
  reviewed_at: string | null;
  review_note: string;
  order: number | null;
  order_number: string | null;
  lines: PurchaseRequestLine[];
};

export type CatalogueRow = { item: number; code: string; name: string; category: string; on_hand: string };
