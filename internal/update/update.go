// Package update copies ClashGate's maintenance slice (panel/cg_update.py, scripts/cmd/clashgate.sh
// do_update): GitHub release checks with a redirect fallback, the sing-box core update with build
// fallbacks, the SingGate self-update, the weekly check record (update-check.json) and the
// detached panel upgrade job (upgrade-status.json). Both the CLI and the panel use it.
package update

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/version"
)

const (
	// CoreRepo is the GitHub repository of the sing-box core.
	CoreRepo = "SagerNet/sing-box"
	// CheckInterval is how often versions are checked and auto update may run (ClashGate: weekly).
	CheckInterval = 7 * 24 * time.Hour
	// UpgradeStaleAfter: a "running" upgrade older than this is treated as finished (ClashGate: 600 s).
	UpgradeStaleAfter = 10 * time.Minute
)

// Message codes. The same strings are declared in internal/panel/errors.go (i18n parity check).
const (
	CodeCheckFailed        = "update_check_failed"
	CodeCoreAssetMissing   = "core_asset_missing"
	CodeCoreDownloadFailed = "core_download_failed"
	CodeCoreBinaryBroken   = "core_binary_broken"
	CodeCoreTooOld         = "core_too_old"
	CodeCoreCheckFailed    = "core_config_check_failed"
	CodeCoreRestartFailed  = "core_restart_failed"
	CodePanelAssetMissing  = "panel_asset_missing"
)

// Error carries a message code for the panel plus the raw detail for logs / the CLI.
type Error struct {
	Code   string
	Params map[string]any
	Detail string
}

func (e *Error) Error() string {
	if e.Detail != "" {
		return e.Detail
	}
	if len(e.Params) > 0 {
		return fmt.Sprintf("%s %v", e.Code, e.Params)
	}
	return e.Code
}

func newErr(code, detail string, params map[string]any) *Error {
	return &Error{Code: code, Detail: strings.TrimSpace(detail), Params: params}
}

// ErrBusy is returned by AcquireLock while another update holds the lock.
var ErrBusy = errors.New("another update is running")

// PanelSlug is the GitHub repository SingGate releases come from (SINGGATE_REPO overrides it).
func PanelSlug() string {
	if s := strings.TrimSpace(os.Getenv("SINGGATE_REPO")); s != "" {
		return s
	}
	return version.RepoSlug
}

// ---------------------------------------------------------------- GitHub releases

// Release describes a published release of a repository.
type Release struct {
	Slug         string
	Tag          string
	Assets       map[string]string
	FromRedirect bool // no file list: download URLs are built from the file names
}

// Version returns the tag without a leading "v".
func (r Release) Version() string {
	return strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(r.Tag), "v"), "V")
}

// AssetURL returns the download URL of a release file, or "" when the release does not have it.
func (r Release) AssetURL(name string) string {
	if u := r.Assets[name]; u != "" {
		return u
	}
	if r.FromRedirect && r.Tag != "" {
		return fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", r.Slug, r.Tag, name)
	}
	return ""
}

func userAgent() string { return "SingGate/" + version.Running }

// FetchLatestRelease asks the GitHub API (twice), then falls back to the releases/latest redirect,
// which has no file list (ClashGate 1.43: the API is rate limited per IP).
func FetchLatestRelease(slug string) (Release, error) {
	var lastErr error
	for i := 0; i < 2; i++ {
		rel, err := fetchReleaseAPI(slug)
		if err == nil {
			return rel, nil
		}
		lastErr = err
		if i == 0 {
			time.Sleep(time.Second)
		}
	}
	tag, err := latestTagFromRedirect(slug)
	if err == nil && tag != "" {
		return Release{Slug: slug, Tag: tag, Assets: map[string]string{}, FromRedirect: true}, nil
	}
	if err != nil {
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("no release found")
	}
	return Release{}, lastErr
}

type githubRelease struct {
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	TagName    string `json:"tag_name"`
	Assets     []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func fetchReleaseAPI(slug string) (Release, error) {
	var raw githubRelease
	if err := getReleases(slug, "/latest", &raw); err != nil {
		return Release{}, err
	}
	return raw.release(slug)
}

func getReleases(slug, path string, dst any) error {
	client := &http.Client{Timeout: 20 * time.Second}
	req, err := http.NewRequest(http.MethodGet, "https://api.github.com/repos/"+slug+"/releases"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", userAgent())
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub API HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(dst)
}

func (raw githubRelease) release(slug string) (Release, error) {
	if strings.TrimSpace(raw.TagName) == "" {
		return Release{}, errors.New("GitHub API returned no tag")
	}
	rel := Release{Slug: slug, Tag: strings.TrimSpace(raw.TagName), Assets: map[string]string{}}
	for _, a := range raw.Assets {
		if a.Name != "" && a.BrowserDownloadURL != "" {
			rel.Assets[a.Name] = a.BrowserDownloadURL
		}
	}
	return rel, nil
}

func latestTagFromRedirect(slug string) (string, error) {
	client := &http.Client{
		Timeout: 20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequest(http.MethodGet, "https://github.com/"+slug+"/releases/latest", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent())
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	tag := TagFromReleaseURL(resp.Header.Get("Location"))
	if tag == "" {
		return "", fmt.Errorf("releases/latest redirect HTTP %d without a tag", resp.StatusCode)
	}
	return tag, nil
}

// TagFromReleaseURL extracts "v1.2.3" from ".../releases/tag/v1.2.3".
func TagFromReleaseURL(u string) string {
	idx := strings.LastIndex(u, "/tag/")
	if idx < 0 {
		return ""
	}
	tag := u[idx+len("/tag/"):]
	if cut := strings.IndexAny(tag, "?#/"); cut >= 0 {
		tag = tag[:cut]
	}
	return strings.TrimSpace(tag)
}

// LinuxArch maps the running architecture to the release file naming.
func LinuxArch() string {
	if runtime.GOARCH == "arm" {
		return "armv7"
	}
	return runtime.GOARCH
}

// CoreAssetCandidates lists the sing-box builds to try, best first: the default build, then musl, then glibc
// (ClashGate 1.39 / 1.43: a build that fails to download or does not run moves on to the next one).
func CoreAssetCandidates(ver, arch string) []string {
	base := fmt.Sprintf("sing-box-%s-linux-%s", strings.TrimPrefix(ver, "v"), arch)
	return []string{base + ".tar.gz", base + "-musl.tar.gz", base + "-glibc.tar.gz"}
}

// PanelAssetName is the SingGate release file for an architecture (scripts/package.sh).
func PanelAssetName(arch string) string {
	return fmt.Sprintf("singgate-linux-%s.tar.gz", arch)
}

// DownloadTarGzBinary downloads a .tar.gz and installs the file named wantBaseName to dstPath (0755, atomic rename).
func DownloadTarGzBinary(url, wantBaseName, dstPath string) error {
	client := &http.Client{Timeout: 5 * time.Minute}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent())
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: HTTP %d", resp.StatusCode)
	}
	gzr, err := gzip.NewReader(resp.Body)
	if err != nil {
		return err
	}
	defer gzr.Close()
	tr := tar.NewReader(gzr)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg || filepath.Base(hdr.Name) != wantBaseName {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
			return err
		}
		tmpPath := dstPath + ".part"
		f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(f, tr)
		closeErr := f.Close()
		if copyErr != nil || closeErr != nil {
			_ = os.Remove(tmpPath)
			if copyErr != nil {
				return copyErr
			}
			return closeErr
		}
		_ = os.Chmod(tmpPath, 0o755)
		return os.Rename(tmpPath, dstPath)
	}
	return fmt.Errorf("binary %s not found in archive", wantBaseName)
}

func runQuiet(bin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func copyFile(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".part"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// ---------------------------------------------------------------- sing-box core

// CoreResult reports what UpdateCore did.
type CoreResult struct {
	Changed bool
	From    string
	To      string
}

// CoreOptions controls UpdateCore.
type CoreOptions struct {
	// Swap is held while the new binary is checked against config.json, swapped in and restarted
	// (the panel passes its state mutex so an apply cannot run in between). Downloads happen outside it.
	Swap sync.Locker
	// Restart restarts the core after the swap and restores the old binary if it does not come up.
	// When false (CLI `update`) the old binary is kept as <core>.old for RestoreOldCore / DropOldCore.
	Restart bool
	// Slug overrides the core repository (tests).
	Slug string
}

// UpdateCore copies ClashGate's update_mihomo_core_direct: already the latest -> nothing to do;
// otherwise download the first build that downloads and runs, check config.json with it, swap it in.
func UpdateCore(p config.Paths, opt CoreOptions) (CoreResult, error) {
	slug := opt.Slug
	if slug == "" {
		slug = CoreRepo
	}
	cur := config.CoreVersion(p)
	res := CoreResult{From: cur, To: cur}
	rel, err := FetchChannelRelease(slug, Channel())
	if err != nil {
		return res, newErr(CodeCheckFailed, err.Error(), nil)
	}
	latest := rel.Version()
	if latest == "" {
		return res, newErr(CodeCheckFailed, "empty release tag", nil)
	}
	RecordCore(p, cur, latest)
	if cur != "" && !Newer(latest, cur) {
		return res, nil
	}
	tmpBin := p.CoreBin + ".new"
	defer os.Remove(tmpBin)
	if err := stageCore(rel, tmpBin); err != nil {
		return res, err
	}
	if opt.Swap != nil {
		opt.Swap.Lock()
		defer opt.Swap.Unlock()
	}
	if _, err := os.Stat(p.ConfigJSON); err == nil {
		if out, err := runQuiet(tmpBin, "check", "-c", p.ConfigJSON); err != nil {
			return res, newErr(CodeCoreCheckFailed, out, nil)
		}
	}
	oldBin := p.CoreBin + ".old"
	hadOld := false
	if _, err := os.Stat(p.CoreBin); err == nil {
		if err := copyFile(p.CoreBin, oldBin, 0o755); err != nil {
			return res, err
		}
		hadOld = true
	}
	if err := os.Rename(tmpBin, p.CoreBin); err != nil {
		return res, err
	}
	if opt.Restart {
		if out, err := RestartCoreAndWait(p); err != nil {
			if hadOld {
				_ = os.Rename(oldBin, p.CoreBin)
				_, _ = config.RestartCore()
			}
			if out == "" {
				out = err.Error()
			}
			return res, newErr(CodeCoreRestartFailed, out, nil)
		}
		if hadOld {
			_ = os.Remove(oldBin)
		}
	}
	RecordCore(p, latest, latest)
	return CoreResult{Changed: true, From: cur, To: latest}, nil
}

func stageCore(rel Release, tmpBin string) error {
	latest := rel.Version()
	if version.Compare(latest, version.SingBoxMinVersion) < 0 {
		return newErr(CodeCoreTooOld, "", map[string]any{"version": latest, "min": version.SingBoxMinVersion})
	}

	arch := LinuxArch()
	var lastErr error
	found := false
	for _, name := range CoreAssetCandidates(latest, arch) {
		u := rel.AssetURL(name)
		if u == "" {
			continue
		}
		if err := DownloadTarGzBinary(u, "sing-box", tmpBin); err != nil {
			lastErr = newErr(CodeCoreDownloadFailed, name+": "+err.Error(), nil)
			continue
		}
		if out, err := runQuiet(tmpBin, "version"); err != nil || strings.TrimSpace(strings.SplitN(out, "\n", 2)[0]) != "sing-box version "+latest {
			// e.g. a build for another libc or CPU level: try the next one silently.
			lastErr = newErr(CodeCoreBinaryBroken, name+": "+out, nil)
			_ = os.Remove(tmpBin)
			continue
		}
		found = true
		break
	}
	if !found {
		if lastErr == nil {
			lastErr = newErr(CodeCoreAssetMissing, "", map[string]any{"version": latest, "arch": arch})
		}
		return lastErr
	}

	return nil
}

// RestartCoreAndWait restarts the core (a new binary needs a restart, SIGHUP keeps the old one)
// and checks that it stays active.
func RestartCoreAndWait(p config.Paths) (string, error) {
	out, err := config.RestartCore()
	if err != nil {
		return out, err
	}
	if runtime.GOOS != "linux" {
		return out, nil
	}
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(700 * time.Millisecond)
		if config.QueryCoreStatus(p).Active != "active" {
			continue
		}
		// Restart=on-failure would show "active" for a moment even for a core that crashes at once.
		time.Sleep(2 * time.Second)
		if config.QueryCoreStatus(p).Active == "active" {
			return out, nil
		}
	}
	return "sing-box did not stay active after restart", errors.New("core not active")
}

// RestoreOldCore puts <core>.old back (after a failed restart in the CLI flow).
func RestoreOldCore(p config.Paths) bool {
	oldBin := p.CoreBin + ".old"
	if _, err := os.Stat(oldBin); err != nil {
		return false
	}
	return os.Rename(oldBin, p.CoreBin) == nil
}

// DropOldCore removes the <core>.old backup.
func DropOldCore(p config.Paths) {
	_ = os.Remove(p.CoreBin + ".old")
}

// MarkCoreFailed records that `singgate update` could not update the core (ClashGate core_update_failed).
func MarkCoreFailed(p config.Paths, reason string) {
	line := fmt.Sprintf("%d\t%s\n", time.Now().Unix(), strings.ReplaceAll(strings.TrimSpace(reason), "\n", " "))
	_ = config.AtomicWrite(p.CoreUpdateFailed, []byte(line), 0o600)
}

// ClearCoreFailed removes the core failure marker.
func ClearCoreFailed(p config.Paths) {
	_ = os.Remove(p.CoreUpdateFailed)
}

// CoreFailedSince reports whether the marker was written at or after the given unix time.
func CoreFailedSince(p config.Paths, since int64) bool {
	fi, err := os.Stat(p.CoreUpdateFailed)
	if err != nil {
		return false
	}
	return fi.ModTime().Unix() >= since
}

// ---------------------------------------------------------------- SingGate binary

// SelfResult reports what UpdateSelf did.
type SelfResult struct {
	Changed bool
	From    string
	To      string
}

// UpdateSelf installs the latest SingGate release binary when it is strictly newer.
func UpdateSelf(p config.Paths, slug string) (SelfResult, error) {
	res := SelfResult{From: version.Running, To: version.Running}
	rel, err := FetchChannelRelease(slug, Channel())
	if err != nil {
		return res, newErr(CodeCheckFailed, err.Error(), nil)
	}
	latest := rel.Version()
	RecordPanel(p, latest)
	if latest == "" || !Newer(latest, version.Running) {
		return res, nil
	}
	tmp := p.SelfBin + ".new"
	defer os.Remove(tmp)
	if err := stagePanel(rel, tmp); err != nil {
		return res, err
	}
	if err := os.Rename(tmp, p.SelfBin); err != nil {
		return res, err
	}
	return SelfResult{Changed: true, From: version.Running, To: latest}, nil
}

func stagePanel(rel Release, tmp string) error {
	latest := rel.Version()
	name := PanelAssetName(LinuxArch())
	u := rel.AssetURL(name)
	if u == "" {
		return newErr(CodePanelAssetMissing, "", map[string]any{"version": latest, "arch": LinuxArch()})
	}
	if err := DownloadTarGzBinary(u, "singgate", tmp); err != nil {
		return err
	}
	base := strings.SplitN(latest, "-", 2)[0]
	if out, err := runQuiet(tmp, "version"); err != nil {
		return fmt.Errorf("downloaded singgate does not run: %s", out)
	} else if out != "SingGate v"+latest && !(strings.Contains(latest, "-") && out == "SingGate v"+base) {
		return fmt.Errorf("downloaded singgate version does not match v%s", latest)
	}
	return nil
}

// Slot is the last check of one component.
type Slot struct {
	CheckedAt int64  `json:"checked_at"`
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	HasUpdate bool   `json:"has_update"`
}

// CheckState is stored in update-check.json.
type CheckState struct {
	Channel       string `json:"channel,omitempty"`
	Core          Slot   `json:"core"`
	Panel         Slot   `json:"panel"`
	AutoAppliedAt int64  `json:"auto_applied_at,omitempty"`
}

var checkMu sync.Mutex

func trimV(v string) string {
	return strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(v), "v"), "V")
}

// Newer reports whether latest is strictly newer than current (an empty current counts as older).
func Newer(latest, current string) bool {
	latest, current = trimV(latest), trimV(current)
	if latest == "" || version.ParseTuple(latest) == nil {
		return false
	}
	if current == "" {
		return true
	}
	return compareRelease(latest, current) > 0
}

// LoadCheck reads update-check.json (empty when missing).
func LoadCheck(p config.Paths) CheckState {
	checkMu.Lock()
	defer checkMu.Unlock()
	return loadCheckLocked(p)
}

func loadCheckLocked(p config.Paths) CheckState {
	var cs CheckState
	if raw, err := os.ReadFile(p.UpdateCheckJSON); err == nil {
		_ = json.Unmarshal(raw, &cs)
		if cs.Channel == "" {
			cs.Channel = "stable"
		}
		if cs.Channel != Channel() {
			return CheckState{}
		}
	}
	return cs
}

func saveCheckLocked(p config.Paths, cs CheckState) {
	cs.Channel = Channel()
	raw, err := json.MarshalIndent(cs, "", "  ")
	if err != nil {
		return
	}
	_ = config.AtomicWrite(p.UpdateCheckJSON, append(raw, '\n'), 0o600)
}

// RecordCore stores the result of a core version check.
func RecordCore(p config.Paths, current, latest string) {
	checkMu.Lock()
	defer checkMu.Unlock()
	cs := loadCheckLocked(p)
	cs.Core = Slot{CheckedAt: time.Now().Unix(), Current: trimV(current), Latest: trimV(latest), HasUpdate: Newer(latest, current)}
	saveCheckLocked(p, cs)
}

// RecordPanel stores the result of a panel version check against the running version.
func RecordPanel(p config.Paths, latest string) {
	checkMu.Lock()
	defer checkMu.Unlock()
	cs := loadCheckLocked(p)
	cs.Panel = Slot{CheckedAt: time.Now().Unix(), Current: version.Running, Latest: trimV(latest), HasUpdate: Newer(latest, version.Running)}
	saveCheckLocked(p, cs)
}

// MarkAutoApplied records when auto update last ran.
func MarkAutoApplied(p config.Paths, now time.Time) {
	checkMu.Lock()
	defer checkMu.Unlock()
	cs := loadCheckLocked(p)
	cs.AutoAppliedAt = now.Unix()
	saveCheckLocked(p, cs)
}

// Due reports whether a slot is older than CheckInterval.
func Due(s Slot, now time.Time) bool {
	return now.Sub(time.Unix(s.CheckedAt, 0)) >= CheckInterval
}

// PublicView returns the cached results for the UI. has_update is re-checked against what is installed now,
// so a result recorded before an upgrade never keeps showing an update that is already applied (ClashGate).
func PublicView(p config.Paths, coreCurrent string) (core, panel Slot) {
	cs := LoadCheck(p)
	core = cs.Core
	if c := trimV(coreCurrent); c != "" {
		core.Current = c
	}
	core.HasUpdate = cs.Core.Latest != "" && core.Current != "" && Newer(cs.Core.Latest, core.Current)
	panel = cs.Panel
	panel.Current = version.Running
	panel.HasUpdate = Newer(cs.Panel.Latest, version.Running)
	return core, panel
}

// ---------------------------------------------------------------- detached panel upgrade

// UpgradeStatus is stored in upgrade-status.json. It carries only numbers; the log tail is read separately
// (ClashGate: raw log text in the JSON broke it).
type UpgradeStatus struct {
	State      string `json:"state"` // "", "running", "done"
	RC         int    `json:"rc"`
	StartedAt  int64  `json:"started_at"`
	FinishedAt int64  `json:"finished_at,omitempty"`
	From       string `json:"from,omitempty"`
}

// LoadUpgradeStatus reads upgrade-status.json (State "" when missing).
func LoadUpgradeStatus(p config.Paths) UpgradeStatus {
	var st UpgradeStatus
	if raw, err := os.ReadFile(p.UpgradeStatusJSON); err == nil {
		_ = json.Unmarshal(raw, &st)
	}
	return st
}

// UpgradeRunning reports a running upgrade that is not stale.
func UpgradeRunning(p config.Paths, now time.Time) bool {
	st := LoadUpgradeStatus(p)
	return st.State == "running" && now.Sub(time.Unix(st.StartedAt, 0)) < UpgradeStaleAfter
}

func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

// UpgradeScript is the shell run outside the panel's cgroup: `singgate update` restarts the panel itself.
func UpgradeScript(p config.Paths, bin string, started int64) string {
	return jobScript(p, bin, started, "update")
}

func jobScript(p config.Paths, bin string, started int64, command string) string {
	tmp := p.UpgradeStatusJSON + ".tmp"
	env := ""
	if p.Root != config.DefaultRootDir {
		env = "SINGGATE_ROOT=" + shQuote(p.Root) + " "
	}
	if repo := strings.TrimSpace(os.Getenv("SINGGATE_REPO")); repo != "" {
		env += "SINGGATE_REPO=" + shQuote(repo) + " "
	}
	return fmt.Sprintf(
		"sleep 1; %s%s %s > %s 2>&1; rc=$?; "+
			"printf '{\"state\":\"done\",\"rc\":%%d,\"started_at\":%d,\"finished_at\":%%d}\\n' \"$rc\" \"$(date +%%s)\" > %s && mv -f %s %s",
		env, shQuote(bin), command, shQuote(p.UpgradeLog), started, shQuote(tmp), shQuote(tmp), shQuote(p.UpgradeStatusJSON))
}

// StartUpgradeJob launches `singgate update` detached from the panel (systemd-run, else setsid),
// copying ClashGate's start_upgrade_job.
func StartUpgradeJob(p config.Paths) error { return startJob(p, "update") }

func StartChannelJob(p config.Paths, channel string) error {
	if !ValidChannel(channel) || channel == Channel() {
		return errors.New("invalid channel change")
	}
	return startJob(p, "switch-channel "+channel)
}

func startJob(p config.Paths, command string) error {
	if runtime.GOOS != "linux" {
		return errors.New("self-upgrade is only supported on Linux")
	}
	started := time.Now().Unix()
	if raw, err := json.Marshal(UpgradeStatus{State: "running", StartedAt: started, From: version.Running}); err == nil {
		if err := config.AtomicWrite(p.UpgradeStatusJSON, append(raw, '\n'), 0o600); err != nil {
			return err
		}
	}
	bin := p.SelfBin
	if _, err := os.Stat(bin); err != nil {
		bin = "/usr/local/bin/singgate"
	}
	script := jobScript(p, bin, started, command)
	fail := func(err error) error {
		if raw, merr := json.Marshal(UpgradeStatus{State: "done", RC: 127, StartedAt: started, FinishedAt: time.Now().Unix(), From: version.Running}); merr == nil {
			_ = config.AtomicWrite(p.UpgradeStatusJSON, append(raw, '\n'), 0o600)
		}
		_ = os.WriteFile(p.UpgradeLog, []byte(err.Error()+"\n"), 0o600)
		return err
	}
	if sr, err := exec.LookPath("systemd-run"); err == nil {
		unit := "singgate-upgrade-" + strconv.FormatInt(started, 10)
		if exec.Command(sr, "--unit", unit, "--collect", "--quiet", "-p", "KillMode=process", "/bin/sh", "-c", script).Run() == nil {
			return nil
		}
	}
	cmd := exec.Command("setsid", "/bin/sh", "-c", script)
	if err := cmd.Start(); err != nil {
		return fail(err)
	}
	_ = cmd.Process.Release()
	return nil
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

// UpgradeLogTail returns the last n non-empty lines of upgrade.log without ANSI escapes.
func UpgradeLogTail(p config.Paths, n int) string {
	raw, err := os.ReadFile(p.UpgradeLog)
	if err != nil {
		return ""
	}
	if len(raw) > 8192 {
		raw = raw[len(raw)-8192:]
	}
	var lines []string
	for _, l := range strings.Split(ansiRe.ReplaceAllString(string(raw), ""), "\n") {
		if s := strings.TrimSpace(l); s != "" {
			lines = append(lines, s)
		}
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// ---------------------------------------------------------------- update lock

// AcquireLock serialises `singgate update` runs (ClashGate: flock on /run/clashgate-update.lock).
// A lock older than 30 minutes is stale and taken over.
func AcquireLock(p config.Paths) (func(), error) {
	for attempt := 0; attempt < 2; attempt++ {
		f, err := os.OpenFile(p.UpdateLock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, _ = fmt.Fprintf(f, "%d\n", os.Getpid())
			_ = f.Close()
			return func() { _ = os.Remove(p.UpdateLock) }, nil
		}
		fi, serr := os.Stat(p.UpdateLock)
		if serr != nil || time.Since(fi.ModTime()) < 30*time.Minute {
			return nil, ErrBusy
		}
		_ = os.Remove(p.UpdateLock)
	}
	return nil, ErrBusy
}
