---
title: Demo và bàn giao portfolio
sidebar_position: 89
---

# Demo và bàn giao portfolio

DX-OS thể hiện quy trình mua sắm liên phòng ban, đăng nhập Keycloak và kiểm soát quyền
trên Go API. Dữ liệu dùng trong demo là dữ liệu giả lập. Mã nguồn và kiểm thử đi cùng
phiên bản repository được chọn khi trình bày CV.

## Kịch bản năm phút

Chuẩn bị bốn tài khoản Employee, Department Manager, Finance và Auditor bằng script
`Initialize-DevUser.ps1`. Các tài khoản nghiệp vụ phải cùng tổ chức; Employee và Manager
cùng phòng ban. Chọn kỳ ngân sách đang hoạt động và cost center đủ hạn mức.

| Thời gian | Thao tác | Kết quả cần chỉ ra |
| --- | --- | --- |
| 0–1 phút | Employee tạo phiếu mua linh kiện với hai dòng, tổng 8.000.000 VND, rồi gửi duyệt. | Tổng tiền do server tính; phiếu nhận mã, phiên bản và lịch sử gửi. |
| 1–2 phút | Manager cùng phòng duyệt phiếu. | Ngân sách reserved tăng đúng giá trị phiếu. Người tạo phiếu tự duyệt bị chặn. |
| 2–3 phút | Finance duyệt vòng tiếp theo. | Phiếu chuyển sang APPROVED; phần ngân sách giữ chuyển thành committed. |
| 3–4 phút | Finance mở báo cáo và chọn ngày tạo phiếu để mở danh sách chi tiết. | Bộ lọc ngày và tiền tệ được giữ; phiếu nguồn giải thích số liệu báo cáo. |
| 4–5 phút | Auditor mở lịch sử phiếu và sự kiện ngân sách. | Actor, thời điểm và trạng thái khớp từng bước. Auditor có quyền đọc nghiệp vụ trong tổ chức. |

Nếu API trả 409, tải lại phiên bản hiện hành và giải thích thao tác đã thay đổi dữ liệu.
Dùng tài khoản phòng ban khác để trình bày data scope trên dữ liệu thử riêng.

## Đóng góp có bằng chứng

- Commit `592974b` của Tùng bổ sung drill-down phiếu mua sắm theo ngày từ Go API tới
  Angular, cùng hai Go handler test và một Angular HTTP test cho endpoint này.
- Đợt củng cố 30/11/2026 bổ sung tám kịch bản PostgreSQL, retry thông báo có backoff và
  trạng thái DEAD, sửa định dạng để CI tiếp tục chạy các test/build, cùng cập nhật dependency.
- CV nên mô tả phần cá nhân trực tiếp giải thích được qua mã nguồn và demo. Chỉ số về
  người dùng, thời gian tiết kiệm hoặc hiệu quả triển khai cần số đo từ môi trường sử dụng.

## Kiểm tra lại phiên bản

Backend chạy `go test -race -count=1 -timeout=5m ./...` với PostgreSQL test riêng.
Frontend chạy `npm ci`, `npm run format:check`, `npm test -- --watch=false`, `npm run build`
và `npm audit --omit=dev --audit-level=high` bằng Node hỗ trợ theo `package.json` của Angular CLI.
Tài liệu chạy `npm ci`, `npm run typecheck`, `npm run build` và `npm audit --audit-level=high`.

Workflow CI kiểm tra Go, PostgreSQL, Angular, OpenAPI và tài liệu. Workflow GitHub Pages
phụ trách xuất bản tài liệu sau khi cấu hình Pages của repository dùng GitHub Actions.

## Kết quả kiểm chứng ngày 30/11/2026

| Hạng mục | Kết quả thực tế |
| --- | --- |
| Backend | `go vet`, toàn bộ test với `-race` và build ba command đều đạt; tám kịch bản integration chạy với PostgreSQL 18.4 thật. |
| Frontend | Cài sạch bằng `npm ci`; Prettier, 72 test trong 28 file và production build đều đạt. Audit production không phát hiện lỗ hổng. |
| Contract | Spectral 6.15.0 lint OpenAPI không có lỗi. |
| Tài liệu | Typecheck, production build và kiểm tra liên kết đạt. Audit còn 4 mức thấp, 2 mức trung bình; không có mức cao/nghiêm trọng. |
| Docker và nghiệp vụ | Build API/worker/web và chạy đủ 19 migration. `Test-ProcurementWorkflow.ps1` đạt với sáu vai trò: đăng nhập PKCE, duyệt, ngân sách, chứng từ, đặt hàng/nhận hàng, hóa đơn/thanh toán, thông báo và audit. |
| Trình duyệt | Báo cáo, phê duyệt và audit đạt ở 1440 px và 390 px: không tràn trang, menu đóng/mở bằng thao tác touch giả lập, bảng phê duyệt mobile cuộn trong khung. Drill-down trả phiếu nguồn theo đúng ngày/tiền tệ. |

Kiểm thử giao diện dùng Chrome headless với viewport giả lập; chưa kiểm tra trên thiết bị
di động vật lý hoặc các engine khác. Đã sửa chồng ô lọc báo cáo, bảng mobile bị ép cột và
JSON tiếng Việt trong smoke test Windows PowerShell 5.1. Các container, database và tài khoản
demo của lượt kiểm chứng được tạo riêng với dữ liệu giả lập.

Kết quả CI theo từng commit nằm ở [GitHub Actions](https://github.com/tungnguyen2k5vp/DX-OS/actions).
Trang tài liệu được xuất bản tại [GitHub Pages](https://tungnguyen2k5vp.github.io/DX-OS/).

### Mẫu diễn đạt cho CV

> Implemented 8 PostgreSQL integration scenarios using Go/pgx to verify budget contention,
> approval conflicts, idempotent replay and outbox retries; confirmed transaction rollback
> and single-delivery behavior under concurrent workers.

Đây là kết quả kiểm thử trên môi trường lab. Chỉ dùng mô tả này khi đã tự chạy lại và giải
thích được các đoạn mã liên quan; không quy đổi thành số người dùng hay hiệu quả sản xuất.

## Kiểm tra sự kiện DEAD

```sql
SELECT id, event_type, status, attempts, next_attempt_at, last_error
FROM outbox_events
WHERE status IN ('PENDING', 'DEAD')
ORDER BY created_at, id;
```

Giữ sự kiện DEAD để điều tra nguyên nhân. Việc phát lại cần kiểm tra dữ liệu nguồn,
quyền người nhận và unique key trước khi đưa sự kiện trở lại hàng đợi.
