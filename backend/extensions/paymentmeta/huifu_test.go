package paymentmeta

import (
	"testing"
	"time"
)

func TestDateIdentityAndVerifiedACK(t *testing.T) {
	instant := time.Date(2026, 11, 5, 16, 0, 0, 0, time.UTC)
	order := MerchantOrderNo(OverseasProvider, "0123456789abcdef0123456789abcdef", instant)
	if len(order) != 32 || RequestDate(order) != "20261106" {
		t.Fatalf("order=%s", order)
	}
	if RequestDate("HF202602300123456789abcdef012345") != "" || RequestDate("0123456789abcdef0123456789abcdef") != "" {
		t.Fatal("invalid/legacy date parsed")
	}
	if MerchantOrderNo("other", "0123456789abcdef0123456789abcdef", instant) != "0123456789abcdef0123456789abcdef" {
		t.Fatal("unrelated order changed")
	}
	if body, ok := VerifiedACK(OverseasProvider, order); !ok || body != "RECV_ORD_ID_"+order {
		t.Fatal("missing full ACK")
	}
	if _, ok := VerifiedACK("other", order); ok {
		t.Fatal("other provider ACK overridden")
	}
}
