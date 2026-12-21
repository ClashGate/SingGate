package config

import (
	"net"
	"net/http"
	"time"
)

// NewCoreClient never sends local API credentials through an environment proxy.
func NewCoreClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DialContext: (&net.Dialer{Timeout: timeout}).DialContext,
		},
	}
}
