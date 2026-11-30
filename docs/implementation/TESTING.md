# Chiến lược kiểm thử

## 1. Test pyramid

```text
          E2E ít nhưng quan trọng
       Contract / integration tests
          Unit tests số lượng lớn
```

Không dùng E2E để thay unit test business rule.

## 2. Backend

### Unit

- state transition table;
- permission/ownership policy;
- amount/budget/attachment validation;
- idempotency behavior;
- error mapping;
- AI tool precondition.

### Integration

Bộ chạy tự động nằm ở `backend/integration/workflow_test.go`. Khi có biến
`DXOS_TEST_DATABASE_URL`, mỗi lượt tạo một database `dxos_test_*` mới, chạy migration
bằng entry point `cmd/migrate` hai lần để kiểm tra checksum, rồi dọn đúng database vừa tạo.
Tài khoản kiểm thử cần quyền tạo database. URL đầu vào cũng phải trỏ tới một database
`dxos_test_*`; CI dùng PostgreSQL service riêng. Thiếu biến này, nhóm integration được
bỏ qua và unit test vẫn chạy.

```powershell
# Dùng tài khoản và instance dành riêng cho kiểm thử.
$env:DXOS_TEST_DATABASE_URL = 'postgres://dxos_test:<password>@127.0.0.1:5432/dxos_test_ci?sslmode=disable'
Set-Location backend
go test -race -count=1 -timeout=5m ./...
```

Tám kịch bản kiểm tra tranh ngân sách và rollback, duyệt cùng phiên bản, replay đồng thời,
phân quyền phòng ban/tổ chức, sự kiện lỗi cùng sự kiện hợp lệ, phục hồi delivery,
giới hạn năm lần thử và hai worker cùng xử lý. Fixture gây lỗi bằng trigger chỉ tồn tại
trong database kiểm thử của lượt chạy.

- repository với PostgreSQL thật;
- migration từ database rỗng;
- transaction rollback;
- outbox claim/retry;
- JWT/JWKS validation;
- Nextcloud/RAGFlow client qua mock server.

### Concurrency

- hai manager approve cùng `version`;
- hai finance approval cạnh tranh cùng budget;
- cùng idempotency key gửi lặp;
- worker claim cùng outbox event.

## 3. Frontend

- component/store unit tests;
- Reactive Form validation;
- role guard/visibility;
- Problem Details hiển thị đúng;
- 409 reload flow;
- upload progress/error;
- accessibility smoke.

## 4. Contract

- OpenAPI lint.
- Backend response khớp schema.
- Angular typed client build được.
- Event payload khớp JSON Schema.
- Breaking change detector trong CI.

## 5. E2E nghiệp vụ

| ID | Kịch bản | Kết quả |
|---|---|---|
| E2E-01 | employee login và tạo draft | phiếu có mã/version |
| E2E-02 | submit thiếu báo giá khi vượt ngưỡng | 422, không đổi status |
| E2E-03 | requester tự approve | 403 và security audit |
| E2E-04 | manager khác department approve | 403 |
| E2E-05 | manager request changes | requester sửa/resubmit được |
| E2E-06 | manager + finance approve | status APPROVED, budget cập nhật |
| E2E-07 | stale version approve | 409, không double event |
| E2E-08 | dashboard | KPI khớp fixture |
| E2E-09 | RAG | trả lời có nguồn hoặc từ chối |
| E2E-10 | Agent execution chưa approve | bị chặn |
| E2E-11 | Agent approved execute | một tool call, audit đầy đủ |
| E2E-12 | restore demo | môi trường trở lại fixture |

`E2E-01` hiện được tự động hóa bằng:

```powershell
.\scripts\Test-OIDCLogin.ps1 -TestProcurement
```

Script đăng nhập bằng Authorization Code + PKCE, tạo draft, kiểm tra list theo employee scope và đọc
detail. Credential/token chỉ tồn tại trong `data/runtime` đã Git ignore và được xóa sau khi test.

## 6. Security tests

- token thiếu/sai issuer/audience/expired.
- role tampering và IDOR.
- SQL injection/filter abuse.
- XSS trong title/comment/file name.
- upload file type/size/path traversal.
- SSRF qua URL integration.
- prompt injection từ document.
- rate limit AI/tool.
- secret/token không xuất hiện trong log.

## 7. Data quality

- request code unique.
- required fields not null.
- item/request FK.
- total bằng tổng line total.
- accepted status/currency.
- approved request có approved timestamp.
- dashboard reconciliation với operational data.

## 8. Performance baseline

Cho MVP lab:

- list/detail API p95 dưới 500 ms với dataset demo;
- transition p95 dưới 1 s, không tính downstream async;
- dashboard query có timeout và index;
- upload giới hạn theo policy;
- AI latency báo riêng, không áp SLA web thông thường.

Con số phải được đo trên môi trường Demo/UAT và ghi hardware/dataset.

## 9. CI gate

- Go: gofmt, vet, unit/integration test với race detector và PostgreSQL service; migration từ database rỗng và chạy lặp.
- Angular: Prettier, unit test, production build và audit dependency production.
- OpenAPI: Spectral lint.
- Docusaurus: typecheck, production build/kiểm tra liên kết và audit dependency.

Smoke nghiệp vụ qua Keycloak/Nextcloud và build Docker được chạy riêng khi nghiệm thu.
Full E2E trên nightly, secret scan và image scan chưa được tự động hóa trong workflow hiện tại.

## 10. Bằng chứng nghiệm thu

Mỗi giai đoạn lưu:

- test report;
- log/correlation ID mẫu đã redact;
- ảnh/video demo;
- version/commit/image digest;
- migration version;
- known issues và risk acceptance.
