package update

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/version"
)

func TestPanelTestRevision(t *testing.T) {
	if !Newer("v0.43-test", "0.42-test") ||
		!Newer("v0.43-test", "0.42") ||
		!Newer("v0.43-test.1", "0.43-test") ||
		!Newer("v0.43-test.2", "0.43-test") ||
		!Newer("v0.43-test.2", "0.43-test.1") ||
		!Newer("0.43-test.10", "0.43-test.9") ||
		Newer("0.43-test", "0.43-test") ||
		Newer("0.43-test.1", "0.43-test.2") ||
		Newer("0.43-test.2", "0.43") ||
		!Newer("0.43", "0.43-test.2") {
		t.Fatal("incorrect panel test revision ordering")
	}
}

func TestChannelSelection(t *testing.T) {
	list := []githubRelease{
		{TagName: "v1.15.0-beta.9", Prerelease: true},
		{TagName: "v1.15.0-beta.10", Prerelease: true},
		{TagName: "v1.15.0-rc.1", Draft: true, Prerelease: true},
		{TagName: "v1.15.1"},
		{TagName: "v0.41", Prerelease: true},
		{TagName: "v0.42-test", Prerelease: true},
		{TagName: "v0.42"},
		{TagName: "v0.43-test", Prerelease: true},
		{TagName: "v0.43-test.2", Prerelease: true},
		{TagName: "v0.44-test", Prerelease: true, Draft: true},
		{TagName: "v0.44"},
	}
	for slug, want := range map[string]string{CoreRepo: "1.15.0-beta.10", PanelSlug(): "0.43-test.2"} {
		got, err := selectTestRelease(slug, list)
		if err != nil || got.Version() != want {
			t.Fatalf("%s: %s %v", slug, got.Version(), err)
		}
	}
	if _, err := selectTestRelease(PanelSlug(), list[:4]); err == nil {
		t.Fatal("accepted stable fallback for test")
	}
	if !Newer("1.15.0-beta.10", "1.15.0-beta.9") || !Newer("1.15.0-rc.1", "1.15.0-beta.10") || Newer("1.15.0-beta.1", "1.15.0") {
		t.Fatal("prerelease ordering")
	}
	p := config.NewPaths(t.TempDir())
	old := version.ReleaseChannel
	defer func() { version.ReleaseChannel = old }()
	version.ReleaseChannel = "stable"
	RecordPanel(p, "9.00")
	version.ReleaseChannel = "test"
	if Channel() != "test" || LoadCheck(p).Panel.Latest != "" {
		t.Fatal("reused another channel's cache")
	}

	coreWithBeta := []githubRelease{
		{TagName: "v1.14.11"},
		{TagName: "v1.15.0-beta.9", Prerelease: true},
		{TagName: "v1.15.0-beta.10", Prerelease: true},
		{TagName: "v1.15.0-rc.1", Draft: true, Prerelease: true},
	}
	gotCore, err := selectLatestCoreRelease(coreWithBeta)
	if err != nil || gotCore.Version() != "1.15.0-beta.10" {
		t.Fatalf("selectLatestCoreRelease beta: got %q err=%v, want 1.15.0-beta.10", gotCore.Version(), err)
	}
	coreWithStable := append(coreWithBeta, githubRelease{TagName: "v1.15.0"})
	gotCore, err = selectLatestCoreRelease(coreWithStable)
	if err != nil || gotCore.Version() != "1.15.0" {
		t.Fatalf("selectLatestCoreRelease stable over beta: got %q err=%v, want 1.15.0", gotCore.Version(), err)
	}
}

func TestInstallPair(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux update scripts")
	}
	for _, scenario := range []string{"success", "check failure", "restart failure"} {
		t.Run(scenario, func(t *testing.T) {
			p := config.NewPaths(t.TempDir())
			if err := os.MkdirAll(filepath.Dir(p.SelfBin), 0755); err != nil {
				t.Fatal(err)
			}
			for _, file := range []string{p.SelfBin, p.CoreBin} {
				if err := os.WriteFile(file, []byte("original"), 0755); err != nil {
					t.Fatal(err)
				}
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				name := r.URL.Path[1:]
				script := "#!/bin/sh\necho 'SingGate v0.33'\n"
				if name == "sing-box" {
					script = "#!/bin/sh\nif [ \"$1\" = version ]; then echo 'sing-box version 1.15.0-beta.4'; exit 0; fi\n"
					if scenario == "check failure" {
						script += "exit 1\n"
					}
				}
				gz := gzip.NewWriter(w)
				tw := tar.NewWriter(gz)
				tw.WriteHeader(&tar.Header{Name: name, Size: int64(len(script)), Mode: 0755})
				tw.Write([]byte(script))
				tw.Close()
				gz.Close()
			}))
			defer server.Close()
			panel := Release{Tag: "v0.33", Assets: map[string]string{PanelAssetName(LinuxArch()): server.URL + "/singgate"}}
			core := Release{Tag: "v1.15.0-beta.4", Assets: map[string]string{CoreAssetCandidates("1.15.0-beta.4", LinuxArch())[0]: server.URL + "/sing-box"}}
			restarts := 0
			err := installPair(p, panel, core, func(config.Paths) error {
				restarts++
				if scenario == "restart failure" && restarts == 1 {
					return errors.New("service unavailable")
				}
				return nil
			})
			if (err == nil) != (scenario == "success") || restarts != map[string]int{"success": 1, "check failure": 0, "restart failure": 2}[scenario] {
				t.Fatalf("restarts %d, error %v", restarts, err)
			}
			for _, file := range []string{p.SelfBin, p.CoreBin} {
				data, e := os.ReadFile(file)
				if e != nil || (string(data) == "original") != (err != nil) {
					t.Fatalf("inconsistent installation: %s", file)
				}
			}
		})
	}
}
