package app

import (
	"context"
	"net/http"
	"time"

	"huabutv/backend/extensions/paymentmeta"
	"huabutv/backend/internal/model"
	"huabutv/backend/internal/payment"
)

func newPaymentMerchantOrderNo(providerID string) string {
	return paymentmeta.MerchantOrderNo(providerID, newID(), time.Now())
}

func paymentOrderQuery(order *model.PaymentOrder) payment.QueryRequest {
	return payment.QueryRequest{MerchantOrderNo: order.MerchantOrderNo, CreatedAt: order.CreatedAt, Closing: order.Status == model.PaymentOrderClosing}
}

// Return the verified receipt from the existing acceptance path, never parse an
// untrusted notification a second time to manufacture a successful response.
func (s *Service) AcceptPaymentNotificationResponse(ctx context.Context, providerID, configID string, headers http.Header, rawBody []byte) (int, string, string, error) {
	order, err := s.acceptPaymentNotification(ctx, providerID, configID, headers, rawBody)
	if err != nil {
		return 0, "", "", err
	}
	if body, ok := paymentmeta.VerifiedACK(providerID, order); ok {
		return http.StatusOK, "text/plain; charset=utf-8", body, nil
	}
	status, contentType, body := s.PaymentNotificationResponse(providerID, true)
	return status, contentType, body, nil
}
