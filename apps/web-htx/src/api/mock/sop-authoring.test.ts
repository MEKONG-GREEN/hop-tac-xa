import { describe, expect, it } from "vitest";
import { createApiClient, unwrap } from "@/api/client";
import { newIdempotencyKey } from "@/api/idempotency";
import { mockFetchNoDelay } from "@/api/mock/handler";
import { mockToken } from "@/api/mock/personas";
import { ApiProblem } from "@/api/problem";

// AH-308 (KH-04) trên backend giả lập: Đại diện HTX soạn SOP dùng chung qua Application API, chỉ sửa SOP của mình;
// Thành viên HTX không soạn được.
const app = (persona: string) => createApiClient({ baseUrl: "https://api.test", getAccessToken: () => mockToken(persona), fetch: mockFetchNoDelay });
const H = () => ({ "Idempotency-Key": newIdempotencyKey() });

async function problemOf(p: Promise<unknown>): Promise<ApiProblem> {
  try {
    await p;
  } catch (e) {
    if (e instanceof ApiProblem) return e;
    throw e;
  }
  throw new Error("mong đợi ApiProblem");
}

const body = (name: string) => ({
  name,
  crop: "LUA",
  anchor_name: "Ngày xuống giống",
  scope: "htx" as const,
  stages: [{ seq: 1, name: "Chăm sóc", from_day: 0, to_day: 100 }],
  steps: [{ seq: 1, stage_seq: 1, task_seq: 1, name: "Thu hoạch", activity_code: "thu_hoach" as const, window: { kind: "date_range" as const, anchor: "nxg" as const, from: 95, to: 100 } }],
});

describe("Giả lập AH-308: Đại diện HTX soạn SOP qua Application API", () => {
  it("tạo SOP → Nháp dùng chung của người tạo; phát hành; sửa SOP người khác → 403 sop_not_owner; Thành viên HTX → 403", async () => {
    const rep = app("htx");
    const sop = await unwrap(rep.POST("/v1/cropcycle/sops", { params: { header: H() }, body: body("SOP giả lập của Đại diện HTX") }));
    expect(sop.scope).toBe("system");
    expect(sop.status).toBe("draft");
    expect(sop.created_by).toBe("mock-htx-0001");
    const pub = await unwrap(rep.POST("/v1/cropcycle/sop-versions/{id}/publish", { params: { path: { id: sop.versions[0]!.id }, header: H() } }));
    expect(pub.status).toBe("published");

    const list = await unwrap(rep.GET("/v1/cropcycle/sops", { params: { query: { view: "authoring", limit: 200 } } }));
    const other = list.items.find((t) => t.created_by !== "mock-htx-0001" && t.status === "published");
    expect(other).toBeTruthy();
    const denied = await problemOf(unwrap(rep.POST("/v1/cropcycle/sops/{ref}/retire", { params: { path: { ref: other!.ref }, header: H() }, body: { reason: "Lý do đủ dài để ngừng" } })));
    expect(denied.status).toBe(403);
    expect(denied.code).toBe("cropcycle.sop_not_owner");

    const dup = await problemOf(unwrap(rep.POST("/v1/cropcycle/sops", { params: { header: H() }, body: body("SOP giả lập của Đại diện HTX") })));
    expect(dup.code).toBe("cropcycle.sop_name_taken");
    expect(dup.fieldErrors?.[0]?.field).toBe("name");

    const member = await problemOf(unwrap(app("htx-member").POST("/v1/cropcycle/sops", { params: { header: H() }, body: body("SOP của Thành viên HTX") })));
    expect(member.status).toBe(403);
    // Thành viên HTX vẫn thấy SOP đã phát hành (danh mục dùng chung).
    const seen = await unwrap(app("htx-member").GET("/v1/cropcycle/sops", { params: { query: { limit: 200 } } }));
    expect(seen.items.some((t) => t.ref === sop.ref)).toBe(true);
  });
});
