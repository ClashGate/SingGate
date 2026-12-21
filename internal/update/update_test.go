package update

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/SingboxGate/SingboxGate/internal/config"
	"github.com/SingboxGate/SingboxGate/internal/version"
)

func TestTagFromReleaseURL(t *testing.T) {
	cases := map[string]string{
		"https://github.com/SagerNet/sing-box/releases/tag/v1.14.10":        "v1.14.10",
		"https://github.com/SingboxGate/SingboxGate/releases/tag/v0.03?x=1": "v0.03",
		"https://github.com/SagerNet/sing-box/releases":                     "",
		"": "",
	}
	for in, want := range cases {
		if got := TagFromReleaseURL(in); got != want {
			t.Errorf("TagFromReleaseURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCoreAssetCandidatesOrder(t *testing.T) {
	got := CoreAssetCandidates("v1.14.10", "amd64")
	want := []string{
		"sing-box-1.14.10-linux-amd64.tar.gz",
		"sing-box-1.14.10-linux-amd64-musl.tar.gz",
		"sing-box-1.14.10-linux-amd64-glibc.tar.gz",
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("candidates = %v, want %v", got, want)
	}
	if PanelAssetName("arm64") != "singboxgate-linux-arm64.tar.gz" {
		t.Fatalf("unexpected panel asset name %s", PanelAssetName("arm64"))
	}
}

func TestReleaseAssetURLFromRedirect(t *testing.T) {
	rel := Release{Slug: "SagerNet/sing-box", Tag: "v1.14.10", Assets: map[string]string{}, FromRedirect: true}
	want := "https://github.com/SagerNet/sing-box/releases/download/v1.14.10/sing-box-1.14.10-linux-amd64.tar.gz"
	if got := rel.AssetURL("sing-box-1.14.10-linux-amd64.tar.gz"); got != want {
		t.Fatalf("AssetURL = %q, want %q", got, want)
	}
	api := Release{Slug: "x/y", Tag: "v1", Assets: map[string]string{}}
	if api.AssetURL("missing.tar.gz") != "" {
		t.Fatal("API release without the file must return no URL")
	}
	if rel.Version() != "1.14.10" {
		t.Fatalf("Version() = %q", rel.Version())
	}
}

func TestNewerComparesSegments(t *testing.T) {
	if !Newer("0.10", "0.09") || Newer("0.09", "0.10") || Newer("0.03", "0.03") {
		t.Fatal("segment comparison broken")
	}
	if !Newer("v1.14.10", "1.14.9") || Newer("", "1.0") || !Newer("1.14.10", "") {
		t.Fatal("v prefix / empty handling broken")
	}
}

func TestCheckRecordAndPublicView(t *testing.T) {
	p := config.NewPaths(t.TempDir())
	RecordCore(p, "1.14.9", "1.14.10")
	RecordPanel(p, "99.01")

	core, panel := PublicView(p, "1.14.9")
	if !core.HasUpdate || core.Latest != "1.14.10" {
		t.Fatalf("core slot: %+v", core)
	}
	if !panel.HasUpdate || panel.Current != version.Version {
		t.Fatalf("panel slot: %+v", panel)
	}
	// After the core was upgraded by other means, the cached result must not keep the badge.
	core, _ = PublicView(p, "1.14.10")
	if core.HasUpdate {
		t.Fatal("installed core already at latest must not show an update")
	}

	cs := LoadCheck(p)
	if Due(cs.Core, time.Now()) {
		t.Fatal("a fresh check must not be due")
	}
	if !Due(cs.Core, time.Now().Add(CheckInterval+time.Minute)) {
		t.Fatal("a week-old check must be due")
	}
}

func TestUpgradeStatusAndScript(t *testing.T) {
	dir := t.TempDir()
	p := config.NewPaths(dir)
	if UpgradeRunning(p, time.Now()) {
		t.Fatal("no status file means not running")
	}
	raw := []byte(`{"state":"running","rc":0,"started_at":` + itoa(time.Now().Unix()) + `}`)
	if err := os.WriteFile(p.UpgradeStatusJSON, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if !UpgradeRunning(p, time.Now()) {
		t.Fatal("fresh running status must count as running")
	}
	if UpgradeRunning(p, time.Now().Add(UpgradeStaleAfter+time.Second)) {
		t.Fatal("stale running status must not block a new upgrade")
	}

	script := UpgradeScript(p, "/etc/singboxgate/bin/singboxgate", 1700000000)
	for _, want := range []string{
		"'/etc/singboxgate/bin/singboxgate' update",
		`"started_at":1700000000`,
		`"rc":%d`,
		"$(date +%s)",
		"SINGBOXGATE_ROOT=",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("upgrade script missing %q:\n%s", want, script)
		}
	}
}

func TestAcquireLock(t *testing.T) {
	p := config.NewPaths(t.TempDir())
	release, err := AcquireLock(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AcquireLock(p); err != ErrBusy {
		t.Fatalf("second lock: got %v, want ErrBusy", err)
	}
	release()
	release2, err := AcquireLock(p)
	if err != nil {
		t.Fatalf("lock after release: %v", err)
	}
	release2()
}

func TestCoreFailedMarker(t *testing.T) {
	p := config.NewPaths(t.TempDir())
	start := time.Now().Unix() - 1
	if CoreFailedSince(p, start) {
		t.Fatal("no marker yet")
	}
	MarkCoreFailed(p, "download failed\nsecond line")
	if !CoreFailedSince(p, start) {
		t.Fatal("marker written after start must count")
	}
	ClearCoreFailed(p)
	if CoreFailedSince(p, start) {
		t.Fatal("marker must be gone")
	}
}

func itoa(n int64) string {
	const digits = "0123456789"
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{digits[n%10]}, b...)
		n /= 10
	}
	return string(b)
}
