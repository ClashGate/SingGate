package config

import "testing"

func TestValidateClusterNodeName(t *testing.T) {
	for input, want := range map[string]string{
		"Lab-01":   "Lab-01",
		"  东京节点  ": "东京节点",
		"节点十二":     "节点十二",
	} {
		got, err := ValidateClusterNodeName(input)
		if err != nil || got != want {
			t.Errorf("ValidateClusterNodeName(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, invalid := range []string{
		"", "1234567890123456", "bad\nname", "bad\u200bname",
		"DIRECT", "reject", "REJECT-DROP", " GLOBAL ",
	} {
		if _, err := ValidateClusterNodeName(invalid); err == nil {
			t.Errorf("ValidateClusterNodeName(%q) accepted invalid name", invalid)
		}
	}
}

func TestValidateLocalClusterNodeNameAndTailscaleHostname(t *testing.T) {
	for _, valid := range []string{"Lab-01", "us1", "jp-tokyo-1"} {
		if got, err := ValidateLocalClusterNodeName(valid); err != nil || got != valid {
			t.Errorf("ValidateLocalClusterNodeName(%q) = %q, %v", valid, got, err)
		}
	}
	for _, invalid := range []string{"", "东京节点", "us_1", "-lead", "trail-", "has space", "1234567890123456", "DIRECT"} {
		if _, err := ValidateLocalClusterNodeName(invalid); err == nil {
			t.Errorf("ValidateLocalClusterNodeName(%q) accepted invalid name", invalid)
		}
	}
	if got := TailscaleHostnameFromNodeName(Settings{NodeName: "Free-US"}); got != "free-us" {
		t.Errorf("TailscaleHostnameFromNodeName(Free-US) = %q; want free-us", got)
	}
	if got := TailscaleHostnameFromNodeName(Settings{NodeName: "东京节点"}); got != "singgate" {
		t.Errorf("TailscaleHostnameFromNodeName(中文) = %q; want singgate", got)
	}
}
