package update

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/ClashGate/SingGate/internal/config"
	"github.com/ClashGate/SingGate/internal/version"
)

// Derive the channel from the running panel. A failed switch cannot leave a
// separate preference pointing the old panel at the other feed.
func Channel() string {
	if version.ReleaseChannel == "test" {
		return "test"
	}
	return "stable"
}

func ValidChannel(channel string) bool { return channel == "stable" || channel == "test" }

var (
	// Test prereleases use vX.YY-test (or vX.YY-test.N for multiple test builds of the
	// same base version); also match legacy pure-numeric prereleases (v0.33..v0.41).
	panelTestTag = regexp.MustCompile(`^v[0-9]+\.[0-9]{2}(-test(\.[1-9][0-9]*)?)?$`)
	coreTestTag  = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+-(alpha|beta|rc)\.[0-9]+$`)
	coreAnyTag   = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-(alpha|beta|rc)\.[0-9]+)?$`)
)

func compareRelease(a, b string) int {
	if n := version.Compare(a, b); n != 0 {
		return n
	}
	_, as, _ := strings.Cut(a, "-")
	_, bs, _ := strings.Cut(b, "-")
	ak, an, _ := strings.Cut(as, ".")
	bk, bn, _ := strings.Cut(bs, ".")
	if ak == bk {
		return version.Compare(an, bn)
	}
	if ak == "" {
		return 1
	}
	if bk == "" {
		return -1
	}
	return strings.Compare(ak, bk) // alpha < beta < rc
}

func FetchChannelRelease(slug, channel string) (Release, error) {
	if slug == CoreRepo {
		// Both main (stable) and test channels use the newest sing-box core
		// release (including preview prereleases) so one core baseline is maintained.
		var list []githubRelease
		if err := getReleases(slug, "?per_page=30", &list); err == nil {
			if rel, err := selectLatestCoreRelease(list); err == nil {
				return rel, nil
			}
		}
		return FetchLatestRelease(slug)
	}
	if channel == "stable" {
		return FetchLatestRelease(slug)
	}
	if channel != "test" {
		return Release{}, errors.New("invalid update channel")
	}
	var list []githubRelease
	if err := getReleases(slug, "?per_page=30", &list); err != nil {
		return Release{}, err
	}
	return selectTestRelease(slug, list)
}

func selectLatestCoreRelease(list []githubRelease) (Release, error) {
	var best githubRelease
	for _, r := range list {
		if r.Draft || !coreAnyTag.MatchString(r.TagName) {
			continue
		}
		if best.TagName == "" || compareRelease(r.TagName, best.TagName) > 0 {
			best = r
		}
	}
	if best.TagName == "" {
		return Release{}, fmt.Errorf("%s: no published release", CoreRepo)
	}
	return best.release(CoreRepo)
}

func selectTestRelease(slug string, list []githubRelease) (Release, error) {
	pattern := panelTestTag
	if slug == CoreRepo {
		pattern = coreTestTag
	}
	var best githubRelease
	for _, r := range list {
		if r.Draft || !r.Prerelease || !pattern.MatchString(r.TagName) {
			continue
		}
		if best.TagName == "" || compareRelease(r.TagName, best.TagName) > 0 {
			best = r
		}
	}
	if best.TagName == "" {
		return Release{}, fmt.Errorf("%s: no published test release", slug)
	}
	return best.release(slug)
}

// SwitchChannel is called from a detached CLI job. A channel switch may
// intentionally downgrade both binaries. Never recompile or replace user data.
func SwitchChannel(p config.Paths, channel string) error {
	if !ValidChannel(channel) || channel == Channel() {
		return errors.New("invalid channel change")
	}
	unlock, err := AcquireLock(p)
	if err != nil {
		return err
	}
	defer unlock()
	panel, err := FetchChannelRelease(PanelSlug(), channel)
	if err != nil {
		return err
	}
	core, err := FetchChannelRelease(CoreRepo, channel)
	if err != nil {
		return err
	}
	return installPair(p, panel, core, restartPair)
}

func installPair(p config.Paths, panel, core Release, restart func(config.Paths) error) error {
	panelTmp, coreTmp := p.SelfBin+".new", p.CoreBin+".new"
	defer os.Remove(panelTmp)
	defer os.Remove(coreTmp)
	if err := stagePanel(panel, panelTmp); err != nil {
		return err
	}
	if err := stageCore(core, coreTmp); err != nil {
		return err
	}
	if out, err := runQuiet(coreTmp, "check", "-c", p.ConfigJSON); err != nil {
		return fmt.Errorf("sing-box %s check: %w: %.600s", core.Version(), err, out)
	}
	oldPanel, oldCore := p.SelfBin+".previous", p.CoreBin+".previous"
	if err := copyFile(p.SelfBin, oldPanel, 0755); err != nil {
		return err
	}
	if err := copyFile(p.CoreBin, oldCore, 0755); err != nil {
		os.Remove(oldPanel)
		return err
	}
	if err := os.Rename(coreTmp, p.CoreBin); err != nil {
		os.Remove(oldPanel)
		os.Remove(oldCore)
		return err
	}
	if err := os.Rename(panelTmp, p.SelfBin); err != nil {
		os.Remove(oldPanel)
		return errors.Join(err, os.Rename(oldCore, p.CoreBin))
	}
	if err := restart(p); err != nil {
		rollback := errors.Join(os.Rename(oldPanel, p.SelfBin), os.Rename(oldCore, p.CoreBin))
		if rollback == nil {
			rollback = restart(p)
		}
		return errors.Join(err, rollback)
	}
	os.Remove(oldPanel)
	os.Remove(oldCore)
	ClearCoreFailed(p)
	// The new process must not reuse the previous channel's cached targets.
	os.Remove(p.UpdateCheckJSON)
	return nil
}

func restartPair(p config.Paths) error {
	if _, err := RestartCoreAndWait(p); err != nil {
		return fmt.Errorf("restart sing-box: %w", err)
	}
	if out, err := runQuiet("systemctl", "restart", config.PanelService); err != nil {
		return fmt.Errorf("restart panel: %w: %s", err, out)
	}
	time.Sleep(2 * time.Second)
	if _, err := runQuiet("systemctl", "is-active", "--quiet", config.PanelService); err != nil {
		return fmt.Errorf("panel did not stay active: %w", err)
	}
	return nil
}
