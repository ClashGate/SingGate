//go:build !linux

package config

func SupportsDualStackBind() bool {
	return SupportsIPv6Bind()
}
