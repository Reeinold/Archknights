package desktop

import (
	"fmt"
	"strings"
)

// SupportedLanguages lists all UI languages selectable in the launcher.
var SupportedLanguages = []struct {
	Code  string
	Badge string
	Label string
}{
	{Code: "en", Badge: "EN", Label: "English"},
	{Code: "id", Badge: "ID", Label: "Bahasa Indonesia"},
	{Code: "ja", Badge: "JP", Label: "日本語"},
	{Code: "zh", Badge: "中文", Label: "简体中文"},
	{Code: "ko", Badge: "KO", Label: "한국어"},
}

type LangPack struct {
	Code               string
	Badge              string
	ConsoleBtn         string
	SettingsBtn        string
	ChangeFolderBtn    string
	PauseBtn           string
	CheckUpdates       string
	VerifyRepair       string
	OpenGameFolder     string
	UninstallGame      string
	RunnerWarn         string
	ServerConnected    string
	ServerOffline      string
	NotInstalled       string
	DownloadPaused     string
	IncompleteFmt      string
	StopGameCTA        string
	WorkingCTA         string
	ResumeCTA          string
	DownloadInstallCTA string
	UpdateGameCTA      string
	LaunchCTA          string
	TrayRun            string
	TrayStop           string
	TrayShow           string
	TrayQuit           string
	NoLogs             string
	NoNews             string
	LogsHint           string
	SaveLogBtn         string
	OpenLogsDirBtn     string
	UninstallTitle     string
	UninstallDetail    string
	CancelBtn          string
	SaveBtn            string
	SettingsTitle      string
	GameDirLabel       string
	RunnerLabel        string
	CustomRunnerLabel  string
	PrefixLabel        string
	WindowModeLabel    string
	WinModeDirect      string
	WinModeVirt        string
	VirtResLabel       string
	ToggleWaylandTitle string
	ToggleWaylandSub   string
	TogglePerfTitle    string
	TogglePerfSub      string
	ToggleGameModeSub   string
	ToggleMangoHudSub   string
	ToggleExpTitle      string
	ToggleExpSub        string
	ParallelLabel       string
	ProxyLabel          string
	ExtraEnvLabel       string
	ClientUpdateReady   string
	ClientUpdateFmt     string
	ClientDownloading   string
	ClientUpdateFailFmt string
	ClientUpdatedNow    string
	UpdateRestartBtn   string
	CheckingUpdates    string
	GameUpdateReadyFmt string
	UpToDateFmt        string
	UpdateCheckFailed  string
	StopBeforeUninst   string
	SaveSettingsErr    string
	SaveFolderErr      string
	PickFolderTitle    string
	SaveLogTitle       string
}

func GetLangPack(code string) LangPack {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "id":
		return LangPack{
			Code:               "id",
			Badge:              "ID",
			ConsoleBtn:         "Konsol",
			SettingsBtn:        "Pengaturan",
			ChangeFolderBtn:    "Pilih Folder",
			PauseBtn:           "Jeda",
			CheckUpdates:       "Cek Update",
			VerifyRepair:       "Verifikasi & Repair (CRC64)",
			OpenGameFolder:     "Buka Folder Game",
			UninstallGame:      "Uninstall Game",
			RunnerWarn:         "Wine / Proton belum terdeteksi — Anda tetap bisa mengunduh & update game sekarang.",
			ServerConnected:    "Yostar API Terhubung",
			ServerOffline:      "Server Offline / Tidak Terjangkau",
			NotInstalled:       "Belum terpasang",
			DownloadPaused:     "Unduhan dijeda",
			IncompleteFmt:      "Belum selesai (%d file tersisa)",
			StopGameCTA:        "HENTIKAN GAME",
			WorkingCTA:         "MEMPROSES...",
			ResumeCTA:          "LANJUTKAN UNDUHAN",
			DownloadInstallCTA: "UNDUH & INSTALL GAME",
			UpdateGameCTA:      "UPDATE GAME",
			LaunchCTA:          "MAIN ARKNIGHTS",
			TrayRun:            "Jalankan Arknights",
			TrayStop:           "Hentikan Arknights",
			TrayShow:           "Tampilkan Launcher",
			TrayQuit:           "Keluar",
			NoLogs:             "Belum ada log.",
			NoNews:             "Belum ada berita resmi.",
			LogsHint:           "Log otomatis tersimpan di: ~/.local/share/arknights-linux-launcher/logs/",
			SaveLogBtn:         "Simpan Log...",
			OpenLogsDirBtn:     "Buka Folder Log",
			UninstallTitle:     "Uninstall Arknights EN?",
			UninstallDetail:    "Hapus semua file game dari folder instalasi? Pengaturan launcher tetap tersimpan.",
			CancelBtn:          "Batal",
			SaveBtn:            "Simpan",
			SettingsTitle:      "Pengaturan — Arknights Linux Client",
			GameDirLabel:       "Folder Download / Instalasi (otomatis membuat subfolder Archknights)",
			RunnerLabel:        "Linux Compatibility Runner (Wine / Proton / UMU)",
			CustomRunnerLabel:  "Perintah Custom Runner",
			PrefixLabel:        "Path WINEPREFIX / Proton Prefix",
			WindowModeLabel:    "Mode Window Game",
			WinModeDirect:      "Direct Native Window (Tanpa Gamescope)",
			WinModeVirt:        "Wine Virtual Desktop (Satukan News Form di dalam window)",
			VirtResLabel:       "Resolusi Virtual Desktop",
			ToggleWaylandTitle: "Proton Wayland",
			ToggleWaylandSub:   "Jalankan Wine secara native di Wayland (eksperimental)",
			TogglePerfTitle:    "Performance Preset (NTSYNC / DXVK / NetGuard)",
			TogglePerfSub:      "Optimalisasi otomatis AMD/NVIDIA/Intel, mulus hingga 120 FPS (tanpa paksa VSync), dan anti-freeze saat reconnect",
			ToggleGameModeSub:  "Aktifkan Feral GameMode untuk prioritas CPU/GPU saat bermain",
			ToggleMangoHudSub:   "Tampilkan overlay FPS dan statistik hardware MangoHud",
			ToggleExpTitle:      "Channel Update Eksperimental",
			ToggleExpSub:        "Terima build pre-release lebih awal (nonaktif = hanya rilis Stabil publik)",
			ParallelLabel:       "Koneksi Paralel",
			ProxyLabel:          "HTTP/HTTPS Proxy (opsional)",
			ExtraEnvLabel:       "Environment Variables Tambahan (KEY=VALUE)",
			ClientUpdateReady:   "Update baru untuk Archknights tersedia!",
			ClientUpdateFmt:     "Update Archknights tersedia: %s (%s)",
			ClientDownloading:   "Mengunduh Archknights %s...",
			ClientUpdateFailFmt: "Gagal memperbarui client: %s",
			ClientUpdatedNow:    "Client berhasil diperbarui otomatis ke versi terbaru!",
			UpdateRestartBtn:   "Update & Restart",
			CheckingUpdates:    "Memeriksa update game & client...",
			GameUpdateReadyFmt: "Update game tersedia: %s → %s",
			UpToDateFmt:        "Game (%s) & Client sudah versi terbaru!",
			UpdateCheckFailed:  "Gagal menghubungi server update Yostar.",
			StopBeforeUninst:   "Hentikan game terlebih dahulu sebelum uninstall.",
			SaveSettingsErr:    "Gagal menyimpan pengaturan: ",
			SaveFolderErr:      "Gagal menyimpan folder download: ",
			PickFolderTitle:    "Pilih Folder Download / Instalasi Arknights",
			SaveLogTitle:       "Simpan Log ke File",
		}
	case "ja", "jp":
		return LangPack{
			Code:               "ja",
			Badge:              "JP",
			ConsoleBtn:         "コンソール",
			SettingsBtn:        "設定",
			ChangeFolderBtn:    "フォルダ変更",
			PauseBtn:           "一時停止",
			CheckUpdates:       "アップデート確認",
			VerifyRepair:       "整合性チェック＆修復 (CRC64)",
			OpenGameFolder:     "ゲームフォルダを開く",
			UninstallGame:      "アンインストール",
			RunnerWarn:         "Wine / Proton が見つかりません — ゲームのダウンロードと更新は可能です。",
			ServerConnected:    "Yostar API 接続済み",
			ServerOffline:      "サーバーに接続できません",
			NotInstalled:       "未インストール",
			DownloadPaused:     "ダウンロード一時停止中",
			IncompleteFmt:      "未完了（残り %d ファイル）",
			StopGameCTA:        "ゲーム終了",
			WorkingCTA:         "処理中...",
			ResumeCTA:          "ダウンロード再開",
			DownloadInstallCTA: "ダウンロード＆インストール",
			UpdateGameCTA:      "アップデート",
			LaunchCTA:          "アークナイツ起動",
			TrayRun:            "アークナイツ起動",
			TrayStop:           "アークナイツ終了",
			TrayShow:           "ランチャーを表示",
			TrayQuit:           "終了",
			NoLogs:             "ログはまだありません。",
			NoNews:             "公式お知らせはまだありません。",
			LogsHint:           "ログ保存先: ~/.local/share/arknights-linux-launcher/logs/",
			SaveLogBtn:         "ログを保存...",
			OpenLogsDirBtn:     "ログフォルダを開く",
			UninstallTitle:     "Arknights EN をアンインストールしますか？",
			UninstallDetail:    "インストールフォルダ内のゲームファイルを削除します。ランチャー設定は保持されます。",
			CancelBtn:          "キャンセル",
			SaveBtn:            "保存",
			SettingsTitle:      "設定 — Arknights Linux Client",
			GameDirLabel:       "インストール先フォルダ（Archknights を自動作成）",
			RunnerLabel:        "Linux 互換ランナー (Wine / Proton / UMU)",
			CustomRunnerLabel:  "カスタムランナーコマンド",
			PrefixLabel:        "WINEPREFIX / Proton プレフィックス",
			WindowModeLabel:    "ウィンドウモード",
			WinModeDirect:      "ネイティブウィンドウ (Gamescope なし)",
			WinModeVirt:        "Wine 仮想デスクトップ",
			VirtResLabel:       "仮想デスクトップ解像度",
			ToggleWaylandTitle: "Proton Wayland",
			ToggleWaylandSub:   "ネイティブ Wayland ドライバーを使用（実験的）",
			TogglePerfTitle:    "パフォーマンスプリセット (NTSYNC / DXVK / NetGuard)",
			TogglePerfSub:      "AMD/NVIDIA/Intel 自動最適化・最大120FPS滑らか描画（VSync強制なし）・再接続フリーズ防止",
			ToggleGameModeSub:  "Feral GameMode でゲーム中の CPU/GPU を最適化",
			ToggleMangoHudSub:   "MangoHud で FPS とシステム情報を表示",
			ToggleExpTitle:      "実験版アップデートチャンネル",
			ToggleExpSub:        "早期プレリリース版を受け取る（オフ = 安定版のみ）",
			ParallelLabel:       "並列接続数",
			ProxyLabel:          "HTTP/HTTPS プロキシ（任意）",
			ExtraEnvLabel:       "追加環境変数 (KEY=VALUE)",
			ClientUpdateReady:   "Archknights の新しいアップデートがあります！",
			ClientUpdateFmt:     "Archknights の更新があります: %s (%s)",
			ClientDownloading:   "Archknights %s をダウンロード中...",
			ClientUpdateFailFmt: "クライアントの更新に失敗しました: %s",
			ClientUpdatedNow:    "クライアントを最新バージョンへ自動更新しました！",
			UpdateRestartBtn:   "更新して再起動",
			CheckingUpdates:    "ゲームとクライアントの更新を確認中...",
			GameUpdateReadyFmt: "ゲーム更新あり: %s → %s",
			UpToDateFmt:        "ゲーム (%s) とクライアントは最新です！",
			UpdateCheckFailed:  "Yostar 更新サーバーに接続できませんでした。",
			StopBeforeUninst:   "アンインストール前にゲームを終了してください。",
			SaveSettingsErr:    "設定の保存に失敗しました: ",
			SaveFolderErr:      "フォルダの保存に失敗しました: ",
			PickFolderTitle:    "インストールフォルダを選択",
			SaveLogTitle:       "ログをファイルに保存",
		}
	case "zh", "cn", "zh-cn":
		return LangPack{
			Code:               "zh",
			Badge:              "中文",
			ConsoleBtn:         "控制台",
			SettingsBtn:        "设置",
			ChangeFolderBtn:    "更改目录",
			PauseBtn:           "暂停",
			CheckUpdates:       "检查更新",
			VerifyRepair:       "校验并修复 (CRC64)",
			OpenGameFolder:     "打开游戏目录",
			UninstallGame:      "卸载游戏",
			RunnerWarn:         "未检测到 Wine / Proton — 您仍可先下载和更新游戏文件。",
			ServerConnected:    "已连接 Yostar API",
			ServerOffline:      "无法连接服务器",
			NotInstalled:       "未安装",
			DownloadPaused:     "下载已暂停",
			IncompleteFmt:      "未完成（缺少 %d 个文件）",
			StopGameCTA:        "停止游戏",
			WorkingCTA:         "处理中...",
			ResumeCTA:          "继续下载",
			DownloadInstallCTA: "下载并安装游戏",
			UpdateGameCTA:      "更新游戏",
			LaunchCTA:          "启动明日方舟",
			TrayRun:            "启动明日方舟",
			TrayStop:           "停止明日方舟",
			TrayShow:           "显示启动器",
			TrayQuit:           "退出",
			NoLogs:             "暂无日志。",
			NoNews:             "暂无官方公告。",
			LogsHint:           "日志自动保存至: ~/.local/share/arknights-linux-launcher/logs/",
			SaveLogBtn:         "保存日志...",
			OpenLogsDirBtn:     "打开日志目录",
			UninstallTitle:     "卸载 Arknights EN？",
			UninstallDetail:    "将删除安装目录中的游戏文件，启动器设置将被保留。",
			CancelBtn:          "取消",
			SaveBtn:            "保存",
			SettingsTitle:      "设置 — Arknights Linux Client",
			GameDirLabel:       "游戏安装目录（自动创建 Archknights 子目录）",
			RunnerLabel:        "Linux 兼容层 (Wine / Proton / UMU)",
			CustomRunnerLabel:  "自定义启动命令",
			PrefixLabel:        "WINEPREFIX / Proton 前缀路径",
			WindowModeLabel:    "游戏窗口模式",
			WinModeDirect:      "原生直出窗口 (无 Gamescope)",
			WinModeVirt:        "Wine 虚拟桌面",
			VirtResLabel:       "虚拟桌面分辨率",
			ToggleWaylandTitle: "Proton Wayland",
			ToggleWaylandSub:   "启用原生 Wayland 驱动（实验性）",
			TogglePerfTitle:    "性能与防卡死预设 (NTSYNC / DXVK / NetGuard)",
			TogglePerfSub:      "自动适配 AMD/NVIDIA/Intel，流畅支持最高 120 FPS（不强制 VSync）与断线重连防假死",
			ToggleGameModeSub:  "游戏时启用 Feral GameMode 优化 CPU/GPU 调度",
			ToggleMangoHudSub:   "显示 MangoHud 帧率与硬件监控",
			ToggleExpTitle:      "实验版更新通道",
			ToggleExpSub:        "接收早期预发布版本（关闭 = 仅接收稳定正式版）",
			ParallelLabel:       "并行下载数",
			ProxyLabel:          "HTTP/HTTPS 代理（可选）",
			ExtraEnvLabel:       "附加环境变量 (KEY=VALUE)",
			ClientUpdateReady:   "检测到 Archknights 新版本更新！",
			ClientUpdateFmt:     "发现 Archknights 更新：%s (%s)",
			ClientDownloading:   "正在下载 Archknights %s...",
			ClientUpdateFailFmt: "客户端更新失败：%s",
			ClientUpdatedNow:    "启动器已自动更新至最新版本！",
			UpdateRestartBtn:   "更新并重启",
			CheckingUpdates:    "正在检查游戏与启动器更新...",
			GameUpdateReadyFmt: "发现游戏更新: %s → %s",
			UpToDateFmt:        "游戏 (%s) 与启动器均为最新版本！",
			UpdateCheckFailed:  "无法连接到 Yostar 更新服务器。",
			StopBeforeUninst:   "卸载前请先停止游戏。",
			SaveSettingsErr:    "保存设置失败: ",
			SaveFolderErr:      "保存下载目录失败: ",
			PickFolderTitle:    "选择游戏安装目录",
			SaveLogTitle:       "保存日志到文件",
		}
	case "ko", "kr":
		return LangPack{
			Code:               "ko",
			Badge:              "KO",
			ConsoleBtn:         "콘솔",
			SettingsBtn:        "설정",
			ChangeFolderBtn:    "폴더 변경",
			PauseBtn:           "일시정지",
			CheckUpdates:       "업데이트 확인",
			VerifyRepair:       "무결성 검사 및 복구 (CRC64)",
			OpenGameFolder:     "게임 폴더 열기",
			UninstallGame:      "게임 제거",
			RunnerWarn:         "Wine / Proton이 감지되지 않았습니다 — 게임 다운로드 및 업데이트는 가능합니다.",
			ServerConnected:    "Yostar API 연결됨",
			ServerOffline:      "서버에 연결할 수 없음",
			NotInstalled:       "설치되지 않음",
			DownloadPaused:     "다운로드 일시정지됨",
			IncompleteFmt:      "미완료 (%d개 파일 누락)",
			StopGameCTA:        "게임 종료",
			WorkingCTA:         "작업 중...",
			ResumeCTA:          "다운로드 재개",
			DownloadInstallCTA: "다운로드 및 설치",
			UpdateGameCTA:      "게임 업데이트",
			LaunchCTA:          "명일방주 실행",
			TrayRun:            "명일방주 실행",
			TrayStop:           "명일방주 종료",
			TrayShow:           "런처 표시",
			TrayQuit:           "종료",
			NoLogs:             "로그가 없습니다.",
			NoNews:             "공식 공지가 없습니다.",
			LogsHint:           "로그 자동 저장 위치: ~/.local/share/arknights-linux-launcher/logs/",
			SaveLogBtn:         "로그 저장...",
			OpenLogsDirBtn:     "로그 폴더 열기",
			UninstallTitle:     "Arknights EN을 제거할까요?",
			UninstallDetail:    "설치 폴더의 모든 게임 파일을 삭제합니다. 런처 설정은 유지됩니다.",
			CancelBtn:          "취소",
			SaveBtn:            "저장",
			SettingsTitle:      "설정 — Arknights Linux Client",
			GameDirLabel:       "설치 폴더 (Archknights 하위 폴더 자동 생성)",
			RunnerLabel:        "Linux 호환 런너 (Wine / Proton / UMU)",
			CustomRunnerLabel:  "사용자 지정 런너 명령",
			PrefixLabel:        "WINEPREFIX / Proton 프리픽스 경로",
			WindowModeLabel:    "게임 창 모드",
			WinModeDirect:      "기본 네이티브 창 (Gamescope 없음)",
			WinModeVirt:        "Wine 가상 데스크톱",
			VirtResLabel:       "가상 데스크톱 해상도",
			ToggleWaylandTitle: "Proton Wayland",
			ToggleWaylandSub:   "네이티브 Wayland 드라이버 사용 (실험적)",
			TogglePerfTitle:    "성능 및 프리징 방지 프리셋 (NTSYNC / DXVK / NetGuard)",
			TogglePerfSub:      "AMD/NVIDIA/Intel 자동 최적화, 최대 120 FPS 부드러운 페이싱(VSync 강제 없음) 및 재연결 프리징 방지",
			ToggleGameModeSub:  "플레이 중 Feral GameMode로 CPU/GPU 우선순위 향상",
			ToggleMangoHudSub:   "MangoHud FPS 및 하드웨어 오버레이 표시",
			ToggleExpTitle:      "실험적 업데이트 채널",
			ToggleExpSub:        "사전 릴리스 빌드 미리 받기 (끄기 = 안정 정식 버전만)",
			ParallelLabel:       "병렬 연결 수",
			ProxyLabel:          "HTTP/HTTPS 프록시 (선택)",
			ExtraEnvLabel:       "추가 환경 변수 (KEY=VALUE)",
			ClientUpdateReady:   "새 Archknights 업데이트가 있습니다!",
			ClientUpdateFmt:     "Archknights 업데이트 가능: %s (%s)",
			ClientDownloading:   "Archknights %s 다운로드 중...",
			ClientUpdateFailFmt: "클라이언트 업데이트 실패: %s",
			ClientUpdatedNow:    "클라이언트가 최신 버전으로 자동 업데이트되었습니다!",
			UpdateRestartBtn:   "업데이트 및 재시작",
			CheckingUpdates:    "게임 및 클라이언트 업데이트 확인 중...",
			GameUpdateReadyFmt: "게임 업데이트 가능: %s → %s",
			UpToDateFmt:        "게임 (%s) 및 클라이언트가 최신 버전입니다!",
			UpdateCheckFailed:  "Yostar 업데이트 서버에 연결할 수 없습니다.",
			StopBeforeUninst:   "제거하기 전에 게임을 먼저 종료해 주세요.",
			SaveSettingsErr:    "설정 저장 실패: ",
			SaveFolderErr:      "다운로드 폴더 저장 실패: ",
			PickFolderTitle:    "게임 설치 폴더 선택",
			SaveLogTitle:       "로그 파일로 저장",
		}
	default:
		return LangPack{
			Code:               "en",
			Badge:              "EN",
			ConsoleBtn:         "Console",
			SettingsBtn:        "Settings",
			ChangeFolderBtn:    "Change Folder",
			PauseBtn:           "Pause",
			CheckUpdates:       "Check Updates",
			VerifyRepair:       "Verify & Repair (CRC64)",
			OpenGameFolder:     "Open Game Folder",
			UninstallGame:      "Uninstall Game",
			RunnerWarn:         "No Wine / Proton detected — you can still download & update game files now.",
			ServerConnected:    "Yostar API Connected",
			ServerOffline:      "Server Unreachable",
			NotInstalled:       "Not installed",
			DownloadPaused:     "Download paused",
			IncompleteFmt:      "Incomplete (%d files missing)",
			StopGameCTA:        "STOP GAME",
			WorkingCTA:         "WORKING...",
			ResumeCTA:          "RESUME DOWNLOAD",
			DownloadInstallCTA: "DOWNLOAD & INSTALL",
			UpdateGameCTA:      "UPDATE GAME",
			LaunchCTA:          "LAUNCH ARKNIGHTS",
			TrayRun:            "Run Arknights",
			TrayStop:           "Stop Arknights",
			TrayShow:           "Show Launcher",
			TrayQuit:           "Quit",
			NoLogs:             "No logs yet.",
			NoNews:             "No official announcements yet.",
			LogsHint:           "Logs are auto-saved to: ~/.local/share/arknights-linux-launcher/logs/",
			SaveLogBtn:         "Save Log As...",
			OpenLogsDirBtn:     "Open Logs Folder",
			UninstallTitle:     "Uninstall Arknights EN?",
			UninstallDetail:    "Remove all installed game files from the install folder? Launcher settings will be kept.",
			CancelBtn:          "Cancel",
			SaveBtn:            "Save",
			SettingsTitle:      "Settings — Arknights Linux Client",
			GameDirLabel:       "Install Directory (auto-creates Archknights subfolder)",
			RunnerLabel:        "Linux Compatibility Runner (Wine / Proton / UMU)",
			CustomRunnerLabel:  "Custom Runner Command",
			PrefixLabel:        "WINEPREFIX / Proton Prefix Path",
			WindowModeLabel:    "Game Window Mode",
			WinModeDirect:      "Direct Native Window (No Gamescope)",
			WinModeVirt:        "Wine Virtual Desktop (Keeps News Form inside window)",
			VirtResLabel:       "Virtual Desktop Resolution",
			ToggleWaylandTitle: "Proton Wayland",
			ToggleWaylandSub:   "Run Wine natively on Wayland (experimental)",
			TogglePerfTitle:    "Performance & Reconnect Preset (NTSYNC / DXVK / NetGuard)",
			TogglePerfSub:      "Auto-tuned for AMD/NVIDIA/Intel, smooth up to 120 FPS (no forced VSync), and WiFi reconnect anti-freeze",
			ToggleGameModeSub:  "Enable Feral GameMode CPU/GPU priority while playing",
			ToggleMangoHudSub:   "Show MangoHud FPS & hardware telemetry overlay",
			ToggleExpTitle:      "Experimental Update Channel",
			ToggleExpSub:        "Receive early pre-release builds (off = Stable public releases only)",
			ParallelLabel:       "Parallel Connections",
			ProxyLabel:          "HTTP/HTTPS Proxy (optional)",
			ExtraEnvLabel:       "Extra Environment Variables (KEY=VALUE)",
			ClientUpdateReady:   "A new Archknights update is available!",
			ClientUpdateFmt:     "Archknights update available: %s (%s)",
			ClientDownloading:   "Downloading Archknights %s...",
			ClientUpdateFailFmt: "Client update failed: %s",
			ClientUpdatedNow:    "Client automatically updated to the latest version!",
			UpdateRestartBtn:   "Update & Restart",
			CheckingUpdates:    "Checking for game & client updates...",
			GameUpdateReadyFmt: "Game update available: %s → %s",
			UpToDateFmt:        "Game (%s) & Client are already up to date!",
			UpdateCheckFailed:  "Failed to reach Yostar update server.",
			StopBeforeUninst:   "Stop the game before uninstalling.",
			SaveSettingsErr:    "Failed to save settings: ",
			SaveFolderErr:      "Failed to save download folder: ",
			PickFolderTitle:    "Select Arknights Download / Install Folder",
			SaveLogTitle:       "Save Log As...",
		}
	}
}

func (lp LangPack) FormatIncomplete(missing int) string {
	if missing <= 0 {
		return lp.DownloadPaused
	}
	return fmt.Sprintf(lp.IncompleteFmt, missing)
}
