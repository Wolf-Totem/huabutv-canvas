package paymenthuifu

import (
	"context"
	"errors"
	"strings"
	"time"

	"huabutv/backend/extensions/paymentmeta"
)

const huifuCloseQueryPath = "/v2/trade/payment/scanpay/closequery"

// A signed failed original payment is already terminal, so another close may
// fail. This is distinct from trans_stat=F on the close/closequery endpoints.
func originalHuifuResult(config Config, merchantOrderNo string, data huifuData) Result {
	result := huifuResult(merchantOrderNo, data)
	_, amountErr := parseYuanToFen(data.TransAmt)
	finished := parseHuifuDateTime(data.EndTime, "")
	bound := data.HuifuID == strings.TrimSpace(config["huifuId"]) && data.HuifuID != "" &&
		(data.ReqSeqID == merchantOrderNo || data.OrgReqSeqID == merchantOrderNo)
	if !result.Paid && data.RespCode == huifuSuccessCode && data.TransStat == "F" && bound && amountErr == nil &&
		result.ProviderTradeNo != "" && !finished.IsZero() {
		result.Closed = true
		result.ProviderStatus = "PAYMENT_FAILED_FINAL"
		result.PaidAt = time.Time{}
	}
	return result
}

func (p *HuifuJspayProvider) requestDates(order string, createdAt time.Time) []string {
	if date := paymentmeta.RequestDate(order); date != "" {
		return []string{date}
	}
	// Historical IDs do not encode req_date. Creation time is a lookup hint,
	// not proof of closure. Retain recent dates for old cross-day refreshes.
	dates := []string{}
	add := func(t time.Time) {
		date := t.In(huifuLocation()).Format("20060102")
		for _, existing := range dates {
			if existing == date {
				return
			}
		}
		dates = append(dates, date)
	}
	if !createdAt.IsZero() {
		add(createdAt)
		add(createdAt.In(huifuLocation()).AddDate(0, 0, 1))
	}
	add(p.now())
	add(p.now().In(huifuLocation()).AddDate(0, 0, -1))
	return dates
}

func (p *HuifuJspayProvider) closureData(config Config, order, originalDate string) map[string]string {
	now := p.now().In(huifuLocation())
	return map[string]string{
		"huifu_id": strings.TrimSpace(config["huifuId"]),
		"req_date": now.Format("20060102"), "req_seq_id": huifuNewSeq("C", order, now),
		"org_req_date": originalDate, "org_req_seq_id": order,
	}
}

func (p *HuifuJspayProvider) queryClosure(ctx context.Context, config Config, order, date string, original Result) (Result, error) {
	var envelope huifuEnvelope
	request := p.closureData(config, order, date)
	if err := p.call(ctx, config, huifuCloseQueryPath, request, &envelope); err != nil {
		return Result{}, err
	}
	data := envelope.Data
	if err := validateClosureIdentifiers(data, request); err != nil {
		return Result{}, err
	}
	if data.RespCode != huifuSuccessCode && data.RespCode != huifuProcessingCode {
		if data.RespCode == "90000000" && data.RespDesc == "业务执行失败[交易不存在]" {
			return Result{}, ErrOrderNotFound
		}
		return Result{}, huifuBusinessError(data.RespCode, data.RespDesc)
	}
	if data.OrgTransStat == huifuTransSuccess {
		// closequery has no payment amount. Obtain complete signed payment
		// evidence instead of granting a zero-amount result from this endpoint.
		originalDate, _ := time.ParseInLocation("20060102", date, huifuLocation())
		payment, err := p.queryOriginal(ctx, config, order, originalDate)
		if err != nil {
			return Result{}, err
		}
		result := huifuResult(order, payment)
		if !result.Paid {
			return Result{}, &ProviderError{Code: "huifu_conflicting_payment", Message: "汇付支付与关单状态不一致，等待复核", Temporary: true}
		}
		return result, nil
	}
	original.MerchantOrderNo = order
	original.Paid = false
	original.Closed = false
	original.ProviderStatus = "CLOSE_PENDING"
	switch data.TransStat {
	case "S":
		original.Closed = data.RespCode == huifuSuccessCode
		if original.Closed {
			original.ProviderStatus = "CLOSE_CONFIRMED"
		}
	case "P":
	case "F":
		original.ProviderStatus = "CLOSE_FAILED"
	case "":
		// An empty state is not the documented P. A successful lookup with no
		// close evidence must not prevent CloseOrder from submitting a close.
		if data.RespCode == huifuSuccessCode {
			original.ProviderStatus = "CLOSE_UNCONFIRMED"
		}
	default:
		return Result{}, &ProviderError{Code: "huifu_close_state_invalid", Message: "汇付返回未识别的关单状态，需复核", Temporary: true}
	}
	return original, nil
}

func validateClosureIdentifiers(data huifuData, request map[string]string) error {
	for key, value := range map[string]string{
		"huifu_id": data.HuifuID, "org_req_seq_id": data.OrgReqSeqID,
		"org_req_date": data.OrgReqDate, "req_seq_id": data.ReqSeqID,
		"req_date": data.ReqDate,
	} {
		if value != "" && value != request[key] {
			return errors.New("汇付关单响应的商户、原交易或请求标识不匹配")
		}
	}
	return nil
}

func (p *HuifuJspayProvider) queryMissingClosure(ctx context.Context, config Config, order string, createdAt time.Time) (Result, error) {
	for _, date := range p.requestDates(order, createdAt) {
		result, err := p.queryClosure(ctx, config, order, date, Result{MerchantOrderNo: order, Currency: "CNY"})
		if errors.Is(err, ErrOrderNotFound) {
			continue
		}
		return result, err
	}
	// Unknown dates or missing payment records are not signed evidence that
	// the original QR is unusable. Do not trigger the host's NOT_FOUND closure.
	return Result{}, &ProviderError{Code: "huifu_original_not_found", Message: "汇付原交易及关单记录暂未匹配，需复核原请求日期", Temporary: true}
}

func (p *HuifuJspayProvider) CloseOrder(ctx context.Context, config Config, request CloseRequest) (Result, error) {
	if err := p.ValidateConfig(config); err != nil {
		return Result{}, err
	}
	if strings.TrimSpace(request.MerchantOrderNo) == "" {
		return Result{}, errors.New("斗拱聚合正扫关单缺少商户订单号")
	}
	order, err := p.queryOriginal(ctx, config, request.MerchantOrderNo, request.CreatedAt)
	if errors.Is(err, ErrOrderNotFound) {
		return p.queryMissingClosure(ctx, config, request.MerchantOrderNo, request.CreatedAt)
	}
	if err != nil {
		return Result{}, err
	}
	result := originalHuifuResult(config, request.MerchantOrderNo, order)
	if result.Paid || result.Closed {
		return result, nil
	}
	if order.TransStat != "P" {
		return Result{}, &ProviderError{Code: "huifu_original_state_unconfirmed", Message: "汇付原交易尚未确认可关单，需复核支付状态", Temporary: true}
	}
	previous, err := p.queryClosure(ctx, config, request.MerchantOrderNo, order.OrgReqDate, result)
	if err == nil && previous.ProviderStatus != "CLOSE_FAILED" && previous.ProviderStatus != "CLOSE_UNCONFIRMED" {
		return previous, nil
	}
	if err != nil && !errors.Is(err, ErrOrderNotFound) {
		return Result{}, err
	}
	var envelope huifuEnvelope
	closeRequest := p.closureData(config, request.MerchantOrderNo, order.OrgReqDate)
	if err := p.call(ctx, config, huifuScanpayClosePath, closeRequest, &envelope); err != nil {
		return Result{}, err
	}
	data := envelope.Data
	if err := validateClosureIdentifiers(data, closeRequest); err != nil {
		return Result{}, err
	}
	if data.OrgTransStat == huifuTransSuccess {
		return p.QueryOrder(ctx, config, QueryRequest{MerchantOrderNo: request.MerchantOrderNo, CreatedAt: request.CreatedAt})
	}
	if data.RespCode == huifuSuccessCode && data.TransStat == huifuCloseSuccess {
		result.Closed, result.Paid, result.ProviderStatus = true, false, "CLOSE_CONFIRMED"
		return result, nil
	}
	// Even terminal/rejected close requests may race with payment or an earlier
	// successful close. Resolve via the dedicated query, never a success toast.
	confirmed, queryErr := p.queryClosure(ctx, config, request.MerchantOrderNo, order.OrgReqDate, result)
	if queryErr == nil && confirmed.ProviderStatus != "CLOSE_UNCONFIRMED" {
		return confirmed, nil
	}
	if queryErr != nil && !errors.Is(queryErr, ErrOrderNotFound) {
		return Result{}, queryErr
	}
	if data.RespCode != huifuSuccessCode && data.RespCode != huifuProcessingCode {
		if data.RespCode == "90000000" && (data.RespDesc == "业务执行失败[交易不存在]" || data.RespDesc == "业务执行失败[重复并发交易]") {
			result.ProviderStatus = "CLOSE_PENDING"
			return result, nil
		}
		return Result{}, huifuBusinessError(data.RespCode, data.RespDesc)
	}
	result.ProviderStatus = "CLOSE_PENDING"
	return result, nil
}
