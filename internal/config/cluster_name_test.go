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
