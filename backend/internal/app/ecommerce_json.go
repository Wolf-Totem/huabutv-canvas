package app

import (
	"reflect"

	"huabutv/backend/internal/ecommerce"
)

func ecommerceParseJSON(raw string, out any) error {
	return ecommerce.ParseJSON(raw, out)
}

func ecommerceRepairJSONSyntax(raw string) string {
	return ecommerce.RepairJSONSyntax(raw)
}

func ecommerceRepairDirectionsTerminalObject(raw string) (string, bool) {
	return ecommerce.RepairDirectionsTerminalObject(raw)
}

func ecommerceCoerce(dst reflect.Value, src any) {
	ecommerce.Coerce(dst, src)
}

func ecommerceLogExcerpt(text string, limit int) string {
	return ecommerce.LogExcerpt(text, limit)
}
