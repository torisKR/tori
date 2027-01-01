package app

import (
	"context"
	"os"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
	"github.com/yetone/alma/desktop-native/internal/toriupdate"
)

// Only the UI goroutine touches App-owned state, surviving Settings reopen.
// No preferences, timers,
// account credentials, backend connection or automatic update checks.
type toriReleasePage struct {
	checking     bool
	result       toriupdate.Result
	lastVerified toriupdate.Result
}

var toriReleaseCheck = toriReleaseCheckInstalled

func toriReleaseCheckInstalled(ctx context.Context, previous toriupdate.Result) toriupdate.Result {
	// Source preview, unsupported OS, and absent reviewed trust anchor cannot
	// reach the OS bundle identity or network.
	if os.Getenv("TORI_SOURCE_PREVIEW") == "1" {
		return toriupdate.Result{Status: toriupdate.Unsupported}
	}
	target := ""
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/arm64":
		target = "macos-arm64"
	case "darwin/amd64":
		target = "macos-x86_64"
	case "windows/arm64":
		target = "windows-arm64"
	case "windows/amd64":
		target = "windows-x64"
	}
	if target == "" {
		return toriupdate.Result{Status: toriupdate.Unsupported}
	}
	if !toriupdate.TrustConfigured() {
		return toriupdate.Result{Status: toriupdate.TrustUnavailable}
	}
	// The native packaging version is numeric even for immutable previews.
	// Never infer a stable channel or installed release sequence from it.
	installed := toriupdate.ReviewedInstalledBuildIdentity()
	if len(installed) == 0 {
		return toriupdate.Result{Status: toriupdate.InstalledIdentityUnavailable}
	}
	name, version, id, ok := mygo.App.NativePackageIdentity()
	return toriupdate.CheckOfficial(ctx, toriupdate.LocalBuild{ProductName: name, Version: version, AppID: id, Target: target, NativeIdentityVerified: ok, SignedInstalledIdentity: installed, PreviousObservation: previous})
}

// These compact status strings live together: manual stable metadata is
// explicitly distinct from preview updates, artifact verification and install.
type toriUpdateWords struct{ title, manual, trust, unsupported, identity, failed, current, candidate string }

var toriUpdateText = map[string]toriUpdateWords{
	"en":    {"Tori release check", "Manual stable releases only. Preview updates and installation are unavailable.", "No reviewed release signing key yet. No network request was made.", "This build cannot check stable releases. Preview updates are unavailable.", "No verified installed release identity or sequence. No network request was made.", "Release verification failed. No update was offered.", "Signed stable metadata matches this version. Installer not verified.", "Signed stable release metadata verified. Installer not verified; installation disabled."},
	"ko":    {"Tori 릴리스 확인", "안정 버전만 수동 확인합니다. 프리뷰 업데이트 및 설치는 지원하지 않습니다.", "검토된 릴리스 서명 키가 없습니다. 네트워크 요청을 보내지 않았습니다.", "이 빌드에서는 안정 버전을 확인할 수 없습니다. 프리뷰 업데이트는 지원하지 않습니다.", "검증된 설치 릴리스 식별 정보와 순번이 없습니다. 네트워크 요청을 보내지 않았습니다.", "릴리스 검증에 실패했습니다. 업데이트를 제공하지 않습니다.", "서명된 안정 버전 정보가 현재 버전과 일치합니다. 설치 파일은 미검증 상태입니다.", "서명된 안정 버전 정보를 검증했습니다. 설치 파일 미검증, 설치 비활성화."},
	"ja":    {"Tori リリースの確認", "安定版のみ手動で確認します。プレビュー更新とインストールは利用できません。", "確認済みの署名鍵がないため、通信していません。", "このビルドでは安定版を確認できません。プレビュー更新は非対応です。", "検証済みのインストール済みリリース情報と連番がないため、通信していません。", "リリースの検証に失敗しました。更新は提供しません。", "署名済みの安定版情報が現在のバージョンと一致します。インストーラーは未検証です。", "署名済み安定版情報を検証しました。インストーラーは未検証、インストールは無効です。"},
	"zh":    {"Tori 版本检查", "仅手动检查稳定版。暂不支持预览版更新和安装。", "尚无经审核的发布签名密钥。未发送网络请求。", "此构建无法检查稳定版。暂不支持预览版更新。", "缺少已验证的本地安装版本标识和发行序号。未发送网络请求。", "发布验证失败。未提供更新。", "签名的稳定版信息与当前版本一致。安装包未验证。", "已验证稳定版签名信息。安装包未验证，安装已禁用。"},
	"zh-TW": {"Tori 版本檢查", "僅手動檢查穩定版。目前不支援預覽版更新和安裝。", "尚無經審核的發行簽章金鑰。未傳送網路請求。", "此建置無法檢查穩定版。目前不支援預覽版更新。", "缺少已驗證的本機安裝發行識別與序號。未傳送網路請求。", "發行驗證失敗。未提供更新。", "簽署的穩定版資訊與目前版本一致。安裝檔未驗證。", "已驗證穩定版簽章資訊。安裝檔未驗證，安裝已停用。"},
	"ru":    {"Проверка выпуска Tori", "Только ручная проверка стабильных выпусков. Обновление предварительных версий и установка недоступны.", "Нет проверенного ключа подписи. Сетевой запрос не отправлен.", "Эта сборка не может проверять стабильные выпуски. Предварительные обновления недоступны.", "Нет проверенной идентификации установленного выпуска и его номера. Сетевой запрос не отправлен.", "Проверка выпуска не пройдена. Обновление не предложено.", "Подписанные данные стабильного выпуска соответствуют текущей версии. Установщик не проверен.", "Подписанные данные стабильного выпуска проверены. Установщик не проверен; установка отключена."},
	"tr":    {"Tori sürüm kontrolü", "Yalnızca kararlı sürümler elle kontrol edilir. Önizleme güncellemeleri ve kurulum kullanılamaz.", "İncelenmiş sürüm imza anahtarı yok. Ağ isteği gönderilmedi.", "Bu derleme kararlı sürümleri kontrol edemez. Önizleme güncellemeleri kullanılamaz.", "Doğrulanmış yüklü sürüm kimliği ve sıra numarası yok. Ağ isteği gönderilmedi.", "Sürüm doğrulaması başarısız. Güncelleme sunulmadı.", "İmzalı kararlı sürüm bilgisi bu sürümle eşleşiyor. Yükleyici doğrulanmadı.", "İmzalı kararlı sürüm bilgisi doğrulandı. Yükleyici doğrulanmadı; kurulum devre dışı."},
	"vi":    {"Kiểm tra bản phát hành Tori", "Chỉ kiểm tra thủ công bản ổn định. Chưa hỗ trợ cập nhật bản xem trước và cài đặt.", "Chưa có khóa ký phát hành được duyệt. Không gửi yêu cầu mạng.", "Bản dựng này không thể kiểm tra bản ổn định. Chưa hỗ trợ cập nhật bản xem trước.", "Chưa có định danh và số thứ tự bản phát hành đã cài đặt được xác minh. Không gửi yêu cầu mạng.", "Không xác minh được bản phát hành. Không cung cấp bản cập nhật.", "Thông tin bản ổn định đã ký khớp phiên bản hiện tại. Chưa xác minh bộ cài.", "Đã xác minh thông tin bản ổn định có chữ ký. Chưa xác minh bộ cài; đã tắt cài đặt."},
}

func toriReleaseWords() toriUpdateWords {
	w, ok := toriUpdateText[i18n.Catalog()]
	if !ok {
		return toriUpdateText["en"]
	}
	return w
}
func toriReleaseDescription(w toriUpdateWords, r toriupdate.Result) string {
	switch r.Status {
	case toriupdate.TrustUnavailable:
		return w.trust
	case toriupdate.Unsupported:
		return w.unsupported
	case toriupdate.InstalledIdentityUnavailable:
		return w.identity
	case toriupdate.VerificationFailed:
		return w.failed
	case toriupdate.Current:
		return w.current + " " + r.Version
	case toriupdate.SignedCandidate:
		return w.candidate + " " + r.Version
	default:
		return w.manual
	}
}
func (a *App) toriReleaseUpdateRow(c *ui.Context, p *theme.Palette) {
	st := &a.toriRelease
	w := toriReleaseWords()
	label := i18n.T("settings.about.checkNow", "Check now")
	if st.checking {
		label = i18n.T("settings.about.checking", "Checking…")
	}
	sRowOf(c.Key("tori-release-update"), p, sRowSpec{title: w.title, desc: toriReleaseDescription(w, st.result), control: func() {
		if sButton(c.Key("tori-release-manual-check"), p, btnOutline, label, st.checking).Clicked() {
			a.toriReleaseManualCheck()
		}
	}})
}
func (a *App) toriReleaseManualCheck() {
	st := &a.toriRelease
	if st.checking || a.rc.parent != nil || a.ctx.Err() != nil {
		return
	}
	st.checking = true
	check := toriReleaseCheck
	previous := st.lastVerified
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
		defer cancel()
		result := check(ctx, previous)
		if a.ctx.Err() != nil {
			return
		}
		a.update(func() {
			st.checking = false
			st.result = result
			if result.HasVerifiedObservation() {
				st.lastVerified = result
			}
		})
	}()
}
