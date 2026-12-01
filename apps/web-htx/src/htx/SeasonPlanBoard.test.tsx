import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { createApiClient } from "@/api/client";
import { MOCK_PERSONAS } from "@/api/mock/personas";
import { AuthContextForTests, type AuthContextValue } from "@/auth/AuthProvider";
import { buildPrincipal } from "@/auth/principal";
import { householdSummary, plannedText, SeasonPlanBoard } from "./SeasonPlanBoard";

describe("AH-125 định dạng", () => {
  it("tiêu đề khối hộ và ngày dự kiến", () => {
    expect(householdSummary({ season_count: 2, active_area_ha: "1.5", land_area_ha: "3" })).toBe("2 vụ · 1,50 / 3,00 ha đang canh tác");
    expect(householdSummary({ season_count: 0, active_area_ha: "0", land_area_ha: null })).toBe("0 vụ · 0,00 / — ha đang canh tác");
    expect(plannedText({ undated: false, from_date: "2026-06-01", to_date: "2026-06-05", expected_date: null })).toBe("01/06/2026 – 05/06/2026");
    expect(plannedText({ undated: false, from_date: "2026-06-01", to_date: null, expected_date: null })).toBe("Từ 01/06/2026");
    expect(plannedText({ undated: true, from_date: null, to_date: null, expected_date: null })).toBe("Chưa đặt ngày");
  });
});

const season = {
  season_ref: "s1", crop_code: "LUA", variety_code: "OM5451", season_code: "DX", season_year: 2026, area_ha: "1.00", status: "open", current_event_id: "e1",
  anchor_date: "2026-06-01", expected_harvest_date: "2026-09-09", progress: { percent: "40.00", done: 2, total: 5, skipped: 0, due: 1, overdue: 1 },
  expected_t: "6.00", expected_straw_t: "2.10", expected_source: "entered",
};
const checklist = {
  season_ref: "s1", current_event_id: "e1", records: [],
  progress: { as_of_date: "2026-07-01", done: 2, skipped: 0, due: 1, overdue: 1, total: 5, percent: "40.00", stages: [
    { seq: 1, name: "Làm đất", status: "done", tasks: [{ seq: 1, stage_seq: 1, task_seq: 1, name: "Cày ải", activity_code: "", window_kind: "date_range", from_date: "2026-05-25", to_date: "2026-05-30",
      expected_date: null, status: "upcoming", undated: false, completion_status: "done_late", done_on: "2026-06-02", can_complete: false }] },
  ] },
};

function renderBoard(personaId: string, queries: string[]) {
  const api = createApiClient({ baseUrl: "https://api.test", getAccessToken: () => "t", fetch: async (input) => {
    const url = new URL((input as Request).url);
    if (url.pathname.startsWith("/v1/masterdata/catalogs/")) {
      const items = url.pathname.endsWith("/crop") ? [{ code: "LUA", name: "Lúa" }] : [{ code: "OM5451", name: "OM 5451" }];
      return Response.json({ items, next_cursor: null });
    }
    if (url.pathname.endsWith("/checklist")) return Response.json(checklist);
    queries.push(url.search);
    return Response.json({ items: [
      { household_ref: "h1", household_code: "HO01", label: "Nguyễn V*** A", label_unavailable: false, land_area_ha: "3", active_area_ha: "1.5", season_count: 1, seasons: [season] },
      { household_ref: "h2", household_code: "HO02", label: null, label_unavailable: true, land_area_ha: "2", active_area_ha: "0", season_count: 0, seasons: [] },
    ], next_cursor: null });
  } });
  const p = MOCK_PERSONAS.find((x) => x.id === personaId)!;
  const principal = buildPrincipal({ sub: p.me.actor_ref, amr: p.amr, realm_access: { roles: p.me.roles } }, p.me);
  return render(<AuthContextForTests.Provider value={{ status: "authenticated", api, principal } as AuthContextValue}>
    <SeasonPlanBoard coopRef="coop" />
  </AuthContextForTests.Provider>);
}

describe("AH-125 Kế hoạch mùa vụ theo nông hộ", () => {
  it("khối hộ đóng sẵn; mở ra thấy dòng vụ; chọn vụ thấy lịch việc dự kiến/thực tế; lọc hộ có vụ", async () => {
    const queries: string[] = [];
    renderBoard("htx-member", queries);
    const head = await screen.findByRole("button", { name: /Nguyễn V\*\*\* A/ });
    expect(head.getAttribute("aria-expanded")).toBe("false");
    expect(head.textContent).toContain("1 vụ · 1,50 / 3,00 ha đang canh tác");
    expect(screen.getByRole("button", { name: /Hộ HO02/ }).textContent).toContain("(không hiện tên)");
    expect(screen.queryByRole("table")).toBeNull();
    fireEvent.click(head);
    const row = screen.getByRole("button", { name: "DX 2026" }).closest("tr")!;
    await waitFor(() => expect(row.textContent).toContain("Lúa"));
    expect(row.textContent).toContain("OM 5451");
    expect(row.textContent).toContain("40%");
    expect(row.textContent).toContain("6,00 tấn");
    expect(row.textContent).toContain("(TV nhập)");
    expect(row.textContent).toContain("2,10 tấn");
    expect(row.textContent).toContain("09/09/2026");
    fireEvent.click(screen.getByRole("button", { name: "DX 2026" }));
    const stage = await screen.findByRole("button", { name: /Làm đất/ });
    expect(stage.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(stage);
    const task = within(screen.getByRole("table", { name: /Làm đất/ })).getByText("Cày ải").closest("tr")!;
    expect(task.textContent).toContain("25/05/2026 – 30/05/2026");
    expect(task.textContent).toContain("02/06/2026");
    expect(task.textContent).toContain("Xong trễ");
    // Thành viên HTX: liên kết sang màn Quản lý nông hộ; không có nút ghi trên màn này.
    expect(screen.getByRole("link", { name: /Quản lý nông hộ/ })).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Mở vụ|Sửa|Xóa|Lưu/ })).toBeNull();
    fireEvent.click(screen.getByLabelText("Chỉ hộ có vụ"));
    await waitFor(() => expect(queries.at(-1)).toContain("with_seasons=true"));
    expect(queries[0]).toContain("limit=20");
  });

  it("Đại diện HTX chỉ xem: không có liên kết thao tác, không có nút ghi", async () => {
    renderBoard("htx", []);
    fireEvent.click(await screen.findByRole("button", { name: /Nguyễn V\*\*\* A/ }));
    await screen.findByRole("button", { name: "DX 2026" });
    expect(screen.queryByRole("link", { name: /Quản lý nông hộ/ })).toBeNull();
    expect(screen.queryByRole("button", { name: /Mở vụ|Sửa|Xóa|Lưu/ })).toBeNull();
  });
});
