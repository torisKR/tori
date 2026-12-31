# Tori: không gian làm việc với tác nhân AI cho phát triển ứng dụng và trò chơi độc lập

[English](README.md) · [한국어](README.ko.md) · [日本語](README.ja.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru.md) · [Türkçe](README.tr.md) · [Tiếng Việt](README.vi.md)

Tori là dự án mã nguồn mở độc lập phát triển từ [Alma](https://github.com/yetone/alma). Dự án giữ cấu trúc mã nguồn ứng dụng máy tính để bàn gốc, máy chủ và ứng dụng di động thực tế, thay vì thay thế bằng một thư viện bot riêng. Công việc hiện tại tập trung vào giới hạn tiếp nhận công việc logic trong phòng, kiểm tra ngoại tuyến và hiển thị minh bạch trạng thái tài nguyên, mức sử dụng.

> **Đây là bản chụp mã nguồn đang phát triển, không phải bản phát hành có thể cài đặt.** Máy chủ Go và ứng dụng máy tính để bàn Go gốc đã được biên dịch trên Linux (amd64). Chưa khởi chạy hoặc đóng gói các tệp thực thi thực tế. Việc đóng gói Node, bản dựng macOS/Windows/iOS/Android, cách ly hoàn toàn khi chạy và mức tiết kiệm CPU/RAM thực tế đều chưa được xác minh.

**Chưa có bản phân phối để cài đặt.** GitHub Releases, Homebrew (macOS) và WinGet (Windows) dự kiến sử dụng cùng các gói phát hành đã được xác minh. [Bản nháp phân phối và điều kiện phát hành](docs/TORI-DISTRIBUTION-DRAFT.md).

## Bắt đầu nhanh: bản demo ngoại tuyến

Chạy từ thư mục gốc của bản sao mã nguồn đã được xem xét, với Go 1.26.0 hoặc phiên bản mới hơn tương thích đã cài đặt. Không cần mô-đun Go của bên thứ ba hay thông tin xác thực.

```sh
go run ./cmd/tori-demo --profile eco
go run ./cmd/tori-demo --profile eco --lang ko
go run ./cmd/tori-demo --profile balanced --json
```

Văn bản của CLI độc lập có tiếng Anh và tiếng Hàn; JSON độc lập ngôn ngữ được đánh dấu `synthetic: true`. Demo sử dụng vai trò mô phỏng cố định để kiểm tra kế hoạch nhắc tên và các ô công việc. Demo không khởi chạy tác nhân hay mô hình, gọi nhà cung cấp, đọc dự án riêng tư hoặc thay đổi GitHub. Đây không phải báo cáo bot đang hoạt động, ranh giới bảo mật hay phép đo hiệu năng ứng dụng. [Hướng dẫn chạy lần đầu và kết quả dự kiến](docs/DEMO.ko-en.md).

## Mã nguồn ứng dụng

| Thành phần | Thư mục mã nguồn |
| --- | --- |
| Ứng dụng máy tính để bàn gốc (Go/MyGo) | [`desktop-native/`](desktop-native/) |
| Máy chủ Go và mã nguồn điều phối bot | [`server-go/`](server-go/) |
| Máy chủ Node / Sidecar | [`electron/`](electron/) |
| Ứng dụng SwiftUI iPhone/iPad | [`ios-native/`](ios-native/) |
| Ứng dụng Kotlin/Compose Android | [`android-native/`](android-native/) |
| Hợp đồng API và bản địa hóa dùng chung | [`shared/`](shared/) |
| Mã nguồn website và dịch vụ riêng | [`website/`](website/), [`relay-server/`](relay-server/), [`share-server/`](share-server/) |

Việc chuyển mã nguồn Alma đã ghim phiên bản thay đổi màn hình chào mừng, tài sản thương hiệu trung tính của Tori, định danh khi chạy và một số ranh giới dịch vụ/đóng gói. Nhạc được bảo hộ, thương hiệu của dự án gốc, tài sản và dữ liệu kiểm thử chưa được xem xét, quy trình vận hành và định danh dịch vụ được chủ động loại bỏ. [Chuyển và nguồn gốc mã nguồn ứng dụng](docs/ALMA-APP-IMPORT.md).

## Phạm vi và giới hạn hiện tại

| Hồ sơ | Ô suy nghĩ đồng thời | Ô phân loại đồng thời |
| --- | ---: | ---: |
| `balanced` (mặc định của dự án gốc) | 6 | 8 |
| `eco` | 2 | 2 |
| `focus` | 1 | 1 |

Đây là các ô tiếp nhận công việc logic độc lập cho phòng, không phải giới hạn số tiến trình hệ điều hành, CPU hoặc RSS. `TORI_BOT_PROFILE` được đọc khi khởi động, không thay đổi kích thước khi đang chạy. Máy chủ dùng `balanced` nếu không thiết lập; cấu hình bản xem trước mã nguồn máy tính để bàn chọn `eco` theo mặc định. Hàng đợi phòng thực tế trì hoãn phân bổ luồng ẩn cho đến khi được tiếp nhận; ở đây chỉ xác nhận các kiểm tra mô phỏng. Bộ phân tích nhắc tên trả về kế hoạch từ vựng, không phải quyền thực thi. [Hàng đợi phòng và kiểm tra mô phỏng](docs/ROOM-QUEUE.md).

- Tùy chọn xem trước cục bộ của bộ điều khiển Claude/Codex chỉ lưu trong bộ nhớ; không tự động chuyển tài khoản, chuyển thông tin xác thực hay thay đổi trạng thái tài khoản nhà cung cấp. Đường dẫn mức sử dụng được kế thừa có thể lên lịch đọc nguồn, không chỉ đọc bộ nhớ đệm thụ động; bản xem trước này không thêm thăm dò hay truy vấn định kỳ. Mức sử dụng thiếu hoặc cũ là chưa biết, không phải bằng 0; số liệu tổng hợp máy chủ báo cáo không nhất thiết là hạn mức riêng của một thiết bị. Quan sát thấy thiết bị đầu cuối Kiro không xác minh cài đặt, đăng nhập hay mức sử dụng; hạn mức ghép nối không khả dụng không có truy vấn thay thế. [Giới hạn xem trước tài khoản và mức sử dụng](docs/TORI-ACCOUNT-PREFERENCES.md).
- Bộ lấy mẫu tài nguyên Linux riêng biệt quan sát tải kiểm thử mô phỏng. Kết quả CPU/RSS lấy mẫu không đo hiệu năng thực tế của ứng dụng Tori hoặc bảo đảm giới hạn tài nguyên. [Bộ lấy mẫu tài nguyên Linux](tools/resource-sampler/README.md).
- Kiểm tra trước tập trung kiểm tra thư mục Linux mô phỏng, không phải trình khởi chạy hoặc bằng chứng cách ly. **Cho đến khi các yêu cầu cách ly khi chạy và dựng bản ứng dụng được nêu trong tài liệu được xác minh độc lập, không khởi chạy ứng dụng máy tính để bàn gốc thực tế, máy chủ, tệp thực thi kiểm tra trước hoặc tự kiểm tra kế thừa, cũng không đóng gói hay phát hành ứng dụng.** Hiện chỉ xác minh việc chạy bản demo ngoại tuyến độc lập và các kiểm thử mô phỏng có phạm vi giới hạn. Tuyệt đối không kiểm thử trên thư mục cá nhân thật của người dùng hoặc tái sử dụng dữ liệu, thông tin xác thực hay định danh dịch vụ Alma. Các bí danh khởi chạy bản xem trước và đóng gói mặc định vẫn bị vô hiệu hóa. [Kiểm tra trước bản xem trước mã nguồn](docs/TORI-PREVIEW-PREFLIGHT.md) · [Ranh giới bản xem trước mã nguồn](TORI_SOURCE_PREVIEW.md).

## Kiểm tra mã nguồn

Mô-đun Go gốc và máy chủ Go khai báo Go 1.26.0, ứng dụng máy tính để bàn gốc khai báo Go 1.27.3. Node và mục tiêu di động cần công cụ riêng. Chạy các kiểm tra mô-đun Go gốc và trình xác minh danh mục mã nguồn từ thư mục gốc kho mã. Các lệnh Go không kiểm thử mô-đun ứng dụng lồng nhau:

```sh
go test -race ./...
go vet ./...
python3 tools/verify_alma_app_import.py
```

Trình xác minh nhập cần bản sao mã nguồn đầy đủ đã được xem xét. CI hiện tại cũng biên dịch máy chủ Go và ứng dụng máy tính để bàn gốc thực tế trên Linux mà không khởi chạy chúng.

## Ghi công và đóng góp

Bản quyền Alma và giấy phép MIT gốc được giữ nguyên; các thông báo bên thứ ba đi kèm phù hợp vẫn có hiệu lực. Không phải mọi tài sản gốc đi kèm đều hiện diện và nguồn gốc giao diện chủ đề chưa được xác minh đầy đủ để phân phối. Tori không phải sản phẩm Alma chính thức, không ngụ ý liên kết hay chứng thực. Kho mã này không cấp quyền sử dụng dịch vụ hoặc cấu hình phát hành của dự án gốc.

[Nguồn gốc mã Alma](docs/ALMA-APP-IMPORT.md) · [Bản kê mã nguồn](docs/alma-import/summary.json) · [Tài sản thương hiệu Tori gốc](docs/ALMA-BRAND-ASSETS.md) · [Thông báo giao diện chủ đề](docs/theme-licenses/NOTICE.md) · [NOTICE](NOTICE) · [Giấy phép MIT](LICENSE)

Đọc chính sách đóng góp và bảo mật trước khi mở Issue. Không đăng thông tin xác thực, nhật ký riêng tư hoặc dữ liệu cá nhân.

[Đóng góp](CONTRIBUTING.md) · [Chính sách bảo mật](SECURITY.md) · [GitHub Issues](https://github.com/torisKR/tori/issues)
