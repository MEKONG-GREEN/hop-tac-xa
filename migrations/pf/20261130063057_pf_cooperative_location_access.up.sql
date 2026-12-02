-- AH-9 (LEGAL-01, NĐ 13/2023, AC3): sổ CHỈ GHI THÊM ghi mỗi lần xem tọa độ GPS ghi nhận của một vụ theo hộ
-- (GET …/seasons/{s}/locations). Ghi trong cùng giao dịch với lần đọc: ghi sổ lỗi thì không trả tọa độ (đóng khi lỗi).
-- Không lưu tọa độ ở sổ này, chỉ người xem, vụ, hộ, số điểm và mục đích.

CREATE TABLE pf_coop.location_access (
 id uuid NOT NULL, tenant_id uuid NOT NULL, stream_key text NOT NULL, seq bigint NOT NULL,
 season_ref uuid NOT NULL, cooperative_ref uuid NOT NULL, household_ref uuid NOT NULL,
 purpose text NOT NULL CHECK (purpose IN ('season_locations')),
 point_count integer NOT NULL CHECK (point_count >= 0),
 event_time timestamptz NOT NULL, recorded_at timestamptz NOT NULL DEFAULT now(),
 actor_ref uuid NOT NULL, device_id text NULL, idem_key text NOT NULL, rule_version text NOT NULL,
 supersedes_id uuid NULL, correction_reason text NULL,
 prev_hash bytea NOT NULL, row_hash bytea NOT NULL,
 PRIMARY KEY (id, recorded_at),
 CHECK (stream_key = 'location_access:' || season_ref::text),
 CHECK (supersedes_id IS NULL AND correction_reason IS NULL)
) PARTITION BY RANGE (recorded_at);
CREATE INDEX location_access_stream ON pf_coop.location_access(tenant_id, stream_key, seq DESC);
CREATE INDEX location_access_actor ON pf_coop.location_access(tenant_id, actor_ref, recorded_at DESC);
SELECT shared.apply_ledger('pf_coop.location_access', 'pf_coop.location_access');
-- Fail-closed: không có vụ theo hộ khớp HTX/hộ thì không thấy, không ghi được dòng nào.
CREATE POLICY p_scope ON pf_coop.location_access AS RESTRICTIVE FOR ALL TO r_cooperative
 USING(EXISTS(SELECT 1 FROM pf_coop.season_current s WHERE s.tenant_id = location_access.tenant_id
   AND s.season_ref = location_access.season_ref AND s.entry_kind = 'household'
   AND s.cooperative_ref = location_access.cooperative_ref AND s.household_ref = location_access.household_ref))
 WITH CHECK(EXISTS(SELECT 1 FROM pf_coop.season_current s WHERE s.tenant_id = location_access.tenant_id
   AND s.season_ref = location_access.season_ref AND s.entry_kind = 'household'
   AND s.cooperative_ref = location_access.cooperative_ref AND s.household_ref = location_access.household_ref));
ALTER TABLE pf_coop.location_access OWNER TO own_cooperative;
REVOKE ALL ON pf_coop.location_access FROM PUBLIC;
GRANT SELECT, INSERT ON pf_coop.location_access TO r_cooperative;

-- DATA-03 (AH-283): tham chiếu HTX mới tham gia chốt ghi/xóa Nút HTX.
SELECT shared.publish_cooperative_references('pf_coop','pf_cooperative_pub','r_cooperative_pub');
