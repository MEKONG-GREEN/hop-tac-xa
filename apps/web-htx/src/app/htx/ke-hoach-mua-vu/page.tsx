"use client";

import { Empty, PageHead } from "@/components/ui";
import { SeasonPlanBoard } from "@/htx/SeasonPlanBoard";
import { CoopPicker, useHtxScope } from "@/htx/scope";

/** AH-125: Kế hoạch mùa vụ theo nông hộ (KHMV-FN-04 R) — Thành viên HTX, Đại diện HTX (chỉ xem), Admin chọn HTX. */
export default function SeasonPlanPage() {
  const scope = useHtxScope();
  const allowed = scope.can("KHMV-FN-04", "R");
  return <>
    <PageHead title="Kế hoạch mùa vụ" subtitle="Các vụ đang canh tác nhóm theo nông hộ: tiến độ, sản lượng, rơm và ngày thu hoạch dự kiến" />
    {!allowed ? <Empty>Vai trò hiện tại không xem được Kế hoạch mùa vụ.</Empty> : <>
      {scope.ownCoop ? null : <div className="card sec"><CoopPicker scope={scope} allowAll={false} /></div>}
      {scope.coopRef ? <SeasonPlanBoard key={scope.coopRef} coopRef={scope.coopRef} /> : <Empty>Chọn một HTX để xem kế hoạch.</Empty>}
    </>}
  </>;
}
