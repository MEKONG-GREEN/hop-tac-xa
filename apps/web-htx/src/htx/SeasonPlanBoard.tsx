"use client";

import Link from "next/link";
import { useState } from "react";
import { unwrap } from "@/api/client";
import type { components } from "@/api/generated/application";
import { usePagedList } from "@/api/pagination";
import { useAuth } from "@/auth/AuthProvider";
import { matrixAllows } from "@/auth/permissions";
import { ProblemAlert } from "@/components/ProblemAlert";
import { Empty, LoadMore, Loading } from "@/components/ui";
import { useCatalogNames } from "@/htx/common";
import { formatDateVi, formatDecimalVi } from "@/lib/exactDecimal";
import { useAsync } from "@/lib/useAsync";

type Household = components["schemas"]["SeasonPlanHousehold"];
type PlanSeason = components["schemas"]["SeasonPlanSeason"];
type Checklist = components["schemas"]["HouseholdChecklist"];
type Task = components["schemas"]["HouseholdTaskProgress"];

const TASK_STATUS: Record<string, string> = {
  upcoming: "Chưa đến hạn", due: "Đến hạn", overdue: "Trễ hạn", waiting_anchor: "Chờ mốc", done: "Đã xong", done_early: "Xong sớm",
  done_on_time: "Xong đúng hạn", done_late: "Xong trễ", skipped: "Bỏ qua",
};
const STAGE_STATUS: Record<string, string> = { not_started: "Chưa thực hiện", in_progress: "Đang thực hiện", done: "Đã xong" };

const ha = (v: string | null | undefined) => (v == null ? "—" : formatDecimalVi(v, { minDecimals: 2, maxDecimals: 4 }));
const tonnes = (v: string | null | undefined) => (v == null ? "—" : `${formatDecimalVi(v, { minDecimals: 2, maxDecimals: 2 })} tấn`);

/** Ngày dự kiến của một việc: khoảng ngày, mốc mở, hoặc chưa có ngày. */
export function plannedText(t: Pick<Task, "undated" | "from_date" | "to_date" | "expected_date">): string {
  if (t.undated) return "Chưa đặt ngày";
  if (t.from_date && t.to_date) return t.from_date === t.to_date ? formatDateVi(t.from_date) : `${formatDateVi(t.from_date)} – ${formatDateVi(t.to_date)}`;
  if (t.from_date) return `Từ ${formatDateVi(t.from_date)}`;
  if (t.expected_date) return formatDateVi(t.expected_date);
  return "Chờ mốc để tính ngày";
}

/** AC1: tiêu đề khối hộ — số vụ và diện tích đang canh tác trên diện tích đất. */
export function householdSummary(h: Pick<Household, "season_count" | "active_area_ha" | "land_area_ha">): string {
  return `${h.season_count} vụ · ${ha(h.active_area_ha)} / ${ha(h.land_area_ha)} ha đang canh tác`;
}

/** AC3: lịch việc của vụ theo giai đoạn (đóng mặc định), ngày dự kiến so với ngày thực tế — chỉ đọc. */
function SeasonSchedule({ coopRef, householdRef, season }: { coopRef: string; householdRef: string; season: PlanSeason }) {
  const { api } = useAuth();
  const [open, setOpen] = useState<Set<number>>(new Set());
  const res = useAsync(() => unwrap(api.GET("/v1/cooperatives/{ref}/households/{household_ref}/seasons/{season_ref}/checklist", {
    params: { path: { ref: coopRef, household_ref: householdRef, season_ref: season.season_ref } },
  })) as Promise<Checklist>, [api, coopRef, householdRef, season.season_ref]);
  const toggle = (seq: number) => setOpen((cur) => {
    const next = new Set(cur);
    if (next.has(seq)) next.delete(seq); else next.add(seq);
    return next;
  });
  return <section aria-label="Lịch việc theo giai đoạn" className="stack" style={{ gap: 6 }}>
    <h4>Lịch việc: dự kiến so với thực tế</h4>
    {res.loading ? <Loading /> : null}
    {res.error ? <ProblemAlert problem={res.error} onRetry={res.reload} /> : null}
    {res.data?.progress.stages.length === 0 ? <Empty>Chưa có việc trong kế hoạch.</Empty> : null}
    {res.data?.progress.stages.map((stage) => <div key={stage.seq}>
      <button type="button" className="btn btn-sm" aria-expanded={open.has(stage.seq)} onClick={() => toggle(stage.seq)}>
        {open.has(stage.seq) ? "▾" : "▸"} {stage.seq}. {stage.name} · {STAGE_STATUS[stage.status] ?? stage.status} · {stage.tasks.length} việc
      </button>
      {open.has(stage.seq) ? <div className="tbl-wrap"><table className="tbl">
        <caption className="sr-only">Việc của giai đoạn {stage.name}</caption>
        <thead><tr><th scope="col">Việc</th><th scope="col">Ngày dự kiến</th><th scope="col">Ngày thực tế</th><th scope="col">Trạng thái</th></tr></thead>
        <tbody>{stage.tasks.map((t) => <tr key={t.seq}>
          <th scope="row">{t.name}</th>
          <td>{plannedText(t)}</td>
          <td>{t.done_on ? formatDateVi(t.done_on) : "—"}</td>
          <td>{TASK_STATUS[t.completion_status] ?? t.completion_status}</td>
        </tr>)}</tbody>
      </table></div> : null}
    </div>)}
  </section>;
}

/** AC2: bảng vụ đang canh tác của một hộ; chọn vụ để xem lịch việc. */
function HouseholdBlock({ coopRef, household, crops, varieties, canManage }: {
  coopRef: string; household: Household; crops: Map<string, string>; varieties: Map<string, string>; canManage: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [picked, setPicked] = useState<string | null>(null);
  const label = household.label ?? (household.household_code ? `Hộ ${household.household_code}` : `Nông hộ ${household.household_ref.slice(-4)}`);
  const season = household.seasons.find((s) => s.season_ref === picked) ?? null;
  return <section className="panel" aria-label={`Nông hộ ${label}`} style={{ marginBottom: 8 }}>
    <button type="button" className="btn btn-sm" aria-expanded={open} onClick={() => setOpen((v) => !v)} style={{ width: "100%", justifyContent: "flex-start" }}>
      {open ? "▾" : "▸"} <b>{label}</b>{household.label_unavailable ? <span className="small mute"> (không hiện tên)</span> : null}
      <span className="small mute" style={{ marginLeft: 8 }}>{householdSummary(household)}</span>
    </button>
    {open ? <div className="stack" style={{ gap: 8, marginTop: 8 }}>
      {household.seasons.length === 0 ? <Empty>Hộ chưa có vụ đang canh tác.</Empty> : <div className="tbl-wrap"><table className="tbl">
        <caption className="sr-only">Vụ đang canh tác của {label}</caption>
        <thead><tr>
          <th scope="col">Vụ</th><th scope="col">Loại cây</th><th scope="col">Giống</th><th scope="col" className="num">Diện tích (ha)</th>
          <th scope="col">Tiến độ</th><th scope="col">Sản lượng dự kiến</th><th scope="col">Rơm dự kiến</th><th scope="col">Ngày thu hoạch dự kiến</th>
        </tr></thead>
        <tbody>{household.seasons.map((s) => <tr key={s.season_ref} aria-selected={s.season_ref === picked}>
          <th scope="row">
            <button type="button" className="btn btn-o btn-sm" aria-pressed={s.season_ref === picked} onClick={() => setPicked(s.season_ref === picked ? null : s.season_ref)}>
              {s.season_code} {s.season_year}
            </button>
          </th>
          <td>{crops.get(s.crop_code) ?? s.crop_code}</td>
          <td>{varieties.get(s.variety_code) ?? s.variety_code}</td>
          <td className="num">{ha(s.area_ha)}</td>
          <td>{s.progress?.percent == null ? "—" : `${formatDecimalVi(s.progress.percent, { maxDecimals: 0 })}%`}{s.progress ? <span className="small mute"> · {s.progress.done}/{s.progress.total - s.progress.skipped} việc{s.progress.overdue ? ` · ${s.progress.overdue} trễ` : ""}</span> : null}</td>
          <td>{tonnes(s.expected_t)}{s.expected_source === "entered" ? <span className="small mute"> (TV nhập)</span> : null}</td>
          <td>{s.expected_straw_t == null ? "—" : tonnes(s.expected_straw_t)}</td>
          <td>{s.expected_harvest_date ? formatDateVi(s.expected_harvest_date) : "—"}</td>
        </tr>)}</tbody>
      </table></div>}
      {season ? <SeasonSchedule coopRef={coopRef} householdRef={household.household_ref} season={season} /> : household.seasons.length ? <p className="small mute">Chọn một vụ để xem lịch việc.</p> : null}
      {canManage ? <Link className="btn btn-o btn-sm" href="/htx/nong-ho">Quản lý vụ ở màn Quản lý nông hộ</Link> : null}
    </div> : null}
  </section>;
}

/**
 * AH-125 (FN-04.4, UX-04): Kế hoạch mùa vụ nhóm theo nông hộ — mỗi hộ một khối thu gọn (đóng mặc định), tải dần theo
 * hộ. Chỉ xem: không có nút tạo, sửa, xóa ở màn này với mọi vai (Đại diện HTX chỉ đọc — AC4); Thành viên HTX có liên
 * kết sang màn Quản lý nông hộ để thao tác. Máy chủ kiểm quyền và phạm vi HTX.
 */
export function SeasonPlanBoard({ coopRef }: { coopRef: string }) {
  const { api, principal } = useAuth();
  const [withSeasons, setWithSeasons] = useState(false);
  const crops = useCatalogNames("crop");
  const varieties = useCatalogNames("rice_variety");
  const canManage = matrixAllows(principal, "KHMV-FN-03", "C");
  const list = usePagedList(
    (cursor) => unwrap(api.GET("/v1/cooperatives/{ref}/season-plans", {
      params: { path: { ref: coopRef }, query: { with_seasons: withSeasons || undefined, cursor, limit: 20 } },
    })),
    [api, coopRef, withSeasons],
  );
  return <section className="card sec" aria-label="Kế hoạch mùa vụ theo nông hộ">
    <div className="row" style={{ justifyContent: "space-between", alignItems: "center" }}>
      <p className="small mute">Mở một hộ để xem các vụ đang canh tác; chọn vụ để so ngày dự kiến với ngày thực tế.</p>
      <label className="row" style={{ gap: 6 }}>
        <input type="checkbox" checked={withSeasons} onChange={(e) => setWithSeasons(e.target.checked)} /> Chỉ hộ có vụ
      </label>
    </div>
    {list.error ? <ProblemAlert problem={list.error} onRetry={list.reload} /> : null}
    {list.loading && !list.items.length ? <Loading /> : null}
    {!list.loading && !list.items.length && !list.error ? <Empty>Không có nông hộ phù hợp.</Empty> : null}
    {list.items.map((h) => <HouseholdBlock key={h.household_ref} coopRef={coopRef} household={h} crops={crops} varieties={varieties} canManage={canManage} />)}
    <LoadMore hasMore={list.hasMore} loading={list.loading} onClick={list.loadMore} />
  </section>;
}
