"use client";

// Lời gọi API của màn "Quy trình SOP" theo vai (AH-308, KH-04). Vai soạn SOP của Admin (sop_admin, platform_admin; vai
// chỉ xem param_approver) dùng Admin API như trước (AH-8). Đại diện HTX soạn SOP vào danh mục dùng chung qua Application
// API — cùng đường dẫn và thân request, đọc ở chế độ soạn (?view=authoring) — vì không dùng Admin API (bắt buộc MFA).
// Đại diện HTX chỉ sửa, tạo phiên bản, phát hành, ngừng áp dụng, xóa SOP do mình tạo (created_by); nhập Excel và gắn
// giống ↔ SOP chỉ ở Admin API. Ẩn nút chỉ là giao diện — máy chủ kiểm lại mọi lời gọi (cropcycle.sop_not_owner).
import { useMemo } from "react";
import { unwrap, type AdminApiClient, type AdminPaths, type ApiClient } from "@/api/client";
import { collectPages } from "@/api/pagination";
import type { AdminCropSOP, CropSOPTemplate } from "@/api/types";
import { useAuth } from "@/auth/AuthProvider";
import { matrixAllows } from "@/auth/permissions";
import { hasRole, ROLES, type Principal } from "@/auth/principal";

/** Cách màn SOP làm việc: Admin API (vai của Admin), Application API (Đại diện HTX), hoặc không có quyền. */
export type SopMode = "admin" | "manager" | "none";

/** Chức năng soạn, phát hành SOP của ma trận App HTX (contracts/htxroles). */
export const SOP_AUTHOR_FN = "KHMV-FN-01-SOP" as const;

export function sopModeOf(p: Pick<Principal, "roles"> | null): SopMode {
  if (hasRole(p, ROLES.sopAdmin, ROLES.platformAdmin, ROLES.paramApprover)) return "admin";
  if (hasRole(p, ROLES.coopManager) && matrixAllows(p, SOP_AUTHOR_FN, "C")) return "manager";
  return "none";
}

type Header = { "Idempotency-Key": string };
type Json<P extends keyof AdminPaths, M extends "post"> = AdminPaths[P][M] extends { requestBody?: { content: { "application/json": infer B } } } ? B : never;
export type SopCreateBody = Json<"/v1/cropcycle/sops", "post">;
export type SopInfoBody = Json<"/v1/cropcycle/sops/{ref}/info", "post">;
export type SopStepsBody = Json<"/v1/cropcycle/sop-versions/{id}/steps", "post">;
export type SopCloneBody = Json<"/v1/cropcycle/sops/{ref}/clone", "post">;

/** Các thao tác của màn SOP — cùng chữ ký cho hai bề mặt API. */
export interface SopApi {
  mode: SopMode;
  /** Được tạo, nhân bản SOP. */
  canCreate: boolean;
  /** Được sửa, tạo phiên bản, phát hành, ngừng áp dụng, xóa SOP này (Đại diện HTX: chỉ SOP do mình tạo). */
  canEdit: (sop: Pick<CropSOPTemplate, "created_by"> | null) => boolean;
  /** Nhập SOP từ Excel và gắn giống ↔ SOP (chỉ vai soạn SOP của Admin API). */
  canAdminTools: boolean;
  list: () => Promise<CropSOPTemplate[]>;
  get: (ref: string) => Promise<AdminCropSOP>;
  create: (body: SopCreateBody, header: Header) => Promise<AdminCropSOP>;
  info: (ref: string, body: SopInfoBody, header: Header) => Promise<AdminCropSOP>;
  steps: (id: string, body: SopStepsBody, header: Header) => Promise<AdminCropSOP>;
  publish: (id: string, header: Header) => Promise<AdminCropSOP>;
  newVersion: (ref: string, header: Header) => Promise<AdminCropSOP>;
  clone: (ref: string, body: SopCloneBody, header: Header) => Promise<AdminCropSOP>;
  retire: (ref: string, reason: string, header: Header) => Promise<AdminCropSOP>;
  remove: (ref: string, header: Header) => Promise<unknown>;
}

function adminSopApi(c: AdminApiClient, p: Pick<Principal, "roles"> | null): SopApi {
  const author = hasRole(p, ROLES.sopAdmin, ROLES.platformAdmin);
  return {
    mode: "admin",
    canCreate: author,
    canEdit: () => author,
    canAdminTools: author,
    list: () => collectPages((cursor) => unwrap(c.GET("/v1/cropcycle/sops", { params: { query: { cursor, limit: 200 } } })), 500),
    get: (ref) => unwrap(c.GET("/v1/cropcycle/sops/{ref}", { params: { path: { ref } } })),
    create: (body, header) => unwrap(c.POST("/v1/cropcycle/sops", { params: { header }, body })),
    info: (ref, body, header) => unwrap(c.POST("/v1/cropcycle/sops/{ref}/info", { params: { path: { ref }, header }, body })),
    steps: (id, body, header) => unwrap(c.POST("/v1/cropcycle/sop-versions/{id}/steps", { params: { path: { id }, header }, body })),
    publish: (id, header) => unwrap(c.POST("/v1/cropcycle/sop-versions/{id}/publish", { params: { path: { id }, header } })),
    newVersion: (ref, header) => unwrap(c.POST("/v1/cropcycle/sops/{ref}/versions", { params: { path: { ref }, header }, body: {} })),
    clone: (ref, body, header) => unwrap(c.POST("/v1/cropcycle/sops/{ref}/clone", { params: { path: { ref }, header }, body })),
    retire: (ref, reason, header) => unwrap(c.POST("/v1/cropcycle/sops/{ref}/retire", { params: { path: { ref }, header }, body: { reason } })),
    remove: (ref, header) => unwrap(c.POST("/v1/cropcycle/sops/{ref}/delete", { params: { path: { ref }, header } })),
  };
}

function managerSopApi(c: ApiClient, actor: string): SopApi {
  const view = "authoring" as const;
  return {
    mode: "manager",
    canCreate: true,
    canEdit: (sop) => !!sop && !!actor && sop.created_by === actor,
    canAdminTools: false,
    list: () => collectPages((cursor) => unwrap(c.GET("/v1/cropcycle/sops", { params: { query: { view, cursor, limit: 200 } } })), 500),
    get: (ref) => unwrap(c.GET("/v1/cropcycle/sops/{ref}", { params: { path: { ref }, query: { view } } })),
    create: (body, header) => unwrap(c.POST("/v1/cropcycle/sops", { params: { header }, body: { ...body, scope: "system", cooperative_ref: null } })),
    info: (ref, body, header) => unwrap(c.POST("/v1/cropcycle/sops/{ref}/info", { params: { path: { ref }, header }, body })),
    steps: (id, body, header) => unwrap(c.POST("/v1/cropcycle/sop-versions/{id}/steps", { params: { path: { id }, header }, body })),
    publish: (id, header) => unwrap(c.POST("/v1/cropcycle/sop-versions/{id}/publish", { params: { path: { id }, header } })),
    newVersion: (ref, header) => unwrap(c.POST("/v1/cropcycle/sops/{ref}/versions", { params: { path: { ref }, header }, body: {} })),
    clone: (ref, body, header) => unwrap(c.POST("/v1/cropcycle/sops/{ref}/clone", { params: { path: { ref }, header }, body })),
    retire: (ref, reason, header) => unwrap(c.POST("/v1/cropcycle/sops/{ref}/retire", { params: { path: { ref }, header }, body: { reason } })),
    remove: (ref, header) => unwrap(c.POST("/v1/cropcycle/sops/{ref}/delete", { params: { path: { ref }, header } })),
  };
}

/** API của màn SOP theo vai người dùng. Vai không soạn, không xem được → Admin API (máy chủ trả 403). */
export function useSopApi(): SopApi {
  const { api, adminApi, principal } = useAuth();
  const mode = sopModeOf(principal);
  const actor = (principal as Partial<Principal> | null)?.subject ?? "";
  return useMemo(() => (mode === "manager" ? managerSopApi(api, actor) : adminSopApi(adminApi, principal)), [mode, api, adminApi, principal, actor]);
}
