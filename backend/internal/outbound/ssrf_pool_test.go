package outbound

import (
	"testing"
	"time"
)

func TestBlockedOutboundIPCoversCloudMetadataAndUnspecifiedRanges(t *testing.T) {
	blocked := []string{
		"http://100.100.100.200/latest/meta-data/",
		"http://100.64.0.1/internal",
		"http://0.1.2.3/test",
		"http://127.0.0.1:8080/healthz",
		"http://169.254.169.254/latest/meta-data/",
	}
	for _, raw := range blocked {
		if _, err := ValidateOutboundURL(raw); err == nil {
			t.Fatalf("expected outbound URL %q to be blocked", raw)
		}
	}
}

func TestOutboundProxyTransportReusesSameProxyURL(t *testing.T) {
	c1 := OutboundHTTPClientWithProxy(10*time.Second, "http://127.0.0.1:7890")
	c2 := OutboundHTTPClientWithProxy(10*time.Second, "http://127.0.0.1:7890")
	if c1.Transport != c2.Transport {
		t.Fatalf("expected pooled proxy transport reuse, got distinct transports")
	}
}
