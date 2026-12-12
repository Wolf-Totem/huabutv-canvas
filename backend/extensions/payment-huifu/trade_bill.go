package paymenthuifu

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

const huifuTradeBillPath = "/v2/trade/check/filequery"
const huifuBillDownloadLimit = 32 << 20
const huifuBillExpandedLimit = 64 << 20
const huifuBillRecordLimit = 5000

type huifuBillFile struct {
	HuifuID     string `json:"huifu_id"`
	FileDate    string `json:"file_date"`
	BillType    string `json:"bill_type"`
	DownloadURL string `json:"download_url"`
}

type huifuBillTask struct {
	HuifuID  string `json:"huifu_id"`
	DataDate string `json:"data_date"`
	BillType string `json:"bill_type"`
	TaskStat string `json:"task_stat"`
}

func billError(code, message string, temporary bool) error {
	return &ProviderError{Code: code, Message: message, Temporary: temporary}
}

// Official contract: file_date is the generation date, one day after the
// transaction date. Empty file_details alone is not evidence of an empty bill.
func (p *HuifuJspayProvider) DownloadTradeBill(ctx context.Context, config Config, billDate time.Time) ([]BillRecord, error) {
	if err := p.ValidateConfig(config); err != nil {
		return nil, err
	}
	date := billDate.In(huifuLocation())
	if billDate.IsZero() || date.Format("20060102") >= p.now().In(huifuLocation()).Format("20060102") {
		return nil, billError("huifu_bill_date_invalid", "汇付交易账单仅支持已结束的交易日期", false)
	}
	request := map[string]string{
		"req_date":   p.now().In(huifuLocation()).Format("20060102"),
		"req_seq_id": huifuNewSeq("B", "", p.now()),
		"huifu_id":   strings.TrimSpace(config["huifuId"]),
		"file_date":  date.AddDate(0, 0, 1).Format("20060102"), "bill_type": "TRADE_BILL",
	}
	var envelope huifuEnvelope
	if err := p.call(ctx, config, huifuTradeBillPath, request, &envelope); err != nil {
		return nil, err
	}
	data := envelope.Data
	if data.RespCode != huifuSuccessCode {
		// Do not return ErrTradeBillNotFound: the host may treat it as an empty
		// day. Missing merchant entitlement and provider errors must stay errors.
		return nil, billError("huifu_bill_query_"+data.RespCode, "汇付账单查询失败，请核对渠道对账单权限及官方返回码", data.RespCode == huifuProcessingCode || data.RespCode == "98888888")
	}
	if data.ReqDate != request["req_date"] || data.ReqSeqID != request["req_seq_id"] {
		return nil, billError("huifu_bill_identity_mismatch", "汇付账单查询响应与请求标识不匹配", false)
	}
	if len(data.FileDetails) > 64 || len(data.TaskDetails) > 64 {
		return nil, billError("huifu_bill_too_large", "汇付账单文件数量超出处理上限", false)
	}
	complete := false
	for _, task := range data.TaskDetails {
		if task.HuifuID != request["huifu_id"] || task.BillType != "TRADE_BILL" || (task.DataDate != "" && task.DataDate != date.Format("20060102")) {
			return nil, billError("huifu_bill_identity_mismatch", "汇付账单任务的商户、类型或交易日期不匹配", false)
		}
		switch task.TaskStat {
		case "S":
		case "F":
			return nil, billError("huifu_bill_generation_failed", "汇付账单生成失败，请联系汇付运营核查任务", false)
		case "", "I", "P", "DP", "FP":
			return nil, billError("huifu_bill_not_ready", "汇付账单尚未生成成功，请稍后重试或联系汇付运营", true)
		default:
			return nil, billError("huifu_bill_task_invalid", "汇付账单生成任务状态未识别", false)
		}
		complete = true
	}
	for _, file := range data.FileDetails {
		if file.HuifuID != request["huifu_id"] || file.BillType != "TRADE_BILL" || file.FileDate != request["file_date"] {
			return nil, billError("huifu_bill_identity_mismatch", "汇付账单文件的商户、类型或生成日期不匹配", false)
		}
		if err := validateHuifuBillURL(file.DownloadURL); err != nil {
			return nil, err
		}
	}
	if len(data.FileDetails) == 0 {
		if complete {
			return []BillRecord{}, nil
		}
		return nil, billError("huifu_bill_not_ready", "汇付未提供账单或成功的生成任务，不能视为空账单", true)
	}
	records := []BillRecord{}
	seenURLs := map[string]bool{}
	seenOrders := map[string]bool{}
	remaining := int64(huifuBillExpandedLimit)
	for _, file := range data.FileDetails {
		if seenURLs[file.DownloadURL] {
			continue
		}
		seenURLs[file.DownloadURL] = true
		body, err := p.downloadBillArchive(ctx, config, file.DownloadURL)
		if err != nil {
			return nil, err
		}
		rows, err := p.parseBillArchive(ctx, body, config["huifuId"], date, &remaining)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if seenOrders[row.MerchantOrderNo] {
				return nil, billError("huifu_bill_duplicate_order", "汇付账单存在重复订单，需人工核对", false)
			}
			seenOrders[row.MerchantOrderNo] = true
			records = append(records, row)
			if len(records) > huifuBillRecordLimit {
				return nil, billError("huifu_bill_too_large", "汇付账单交易数量超出处理上限，需人工分批核对", false)
			}
		}
	}
	encoded, err := json.Marshal(records)
	if err != nil || len(encoded) > (2<<20)-4096 {
		return nil, billError("huifu_bill_too_large", "汇付账单超过宿主 RPC 响应上限，需人工分批核对", false)
	}
	return records, nil
}

func validateHuifuBillURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() != "file.cloudpnr.com" || (u.Port() != "" && u.Port() != "443") || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return billError("huifu_bill_url_invalid", "汇付账单下载地址必须为官方 file.cloudpnr.com HTTPS 地址", false)
	}
	return nil
}

func (p *HuifuJspayProvider) downloadBillArchive(ctx context.Context, config Config, raw string) ([]byte, error) {
	if err := validateHuifuBillURL(raw); err != nil {
		return nil, err
	}
	base, cleanup, err := p.httpClient(config)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	client := *base
	if client.Timeout <= 0 || client.Timeout > 30*time.Second {
		client.Timeout = 30 * time.Second
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return errors.New("汇付账单不允许重定向") }
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, billError("huifu_bill_url_invalid", "汇付账单地址无效", false)
	}
	response, err := client.Do(request)
	if err != nil {
		// url.Error includes the signed URL; never expose it in logs/RPC errors.
		return nil, billError("huifu_bill_download_failed", "汇付账单下载失败，请重新查询账单获取有效链接", true)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, billError("huifu_bill_download_failed", "汇付账单下载被拒绝，请核对下载链路和有效期", true)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, huifuBillDownloadLimit+1))
	if err != nil || len(body) > huifuBillDownloadLimit {
		return nil, billError("huifu_bill_download_invalid", "汇付账单读取失败或文件超出处理上限", false)
	}
	return body, nil
}

func (p *HuifuJspayProvider) parseBillArchive(ctx context.Context, body []byte, merchant string, date time.Time, remaining *int64) ([]BillRecord, error) {
	archive, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil || len(archive.File) == 0 || len(archive.File) > 64 {
		return nil, billError("huifu_bill_archive_invalid", "汇付账单不是有效的 CSV ZIP 文件", false)
	}
	records := []BillRecord{}
	files := 0
	for _, file := range archive.File {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if file.FileInfo().IsDir() {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(file.Name), ".csv") || file.UncompressedSize64 > uint64(*remaining) {
			return nil, billError("huifu_bill_archive_invalid", "汇付账单包含非 CSV 文件或解压数据超出上限", false)
		}
		reader, err := file.Open()
		if err != nil {
			return nil, billError("huifu_bill_archive_invalid", "汇付账单压缩文件损坏", false)
		}
		content, readErr := io.ReadAll(io.LimitReader(reader, *remaining+1))
		_ = reader.Close()
		if readErr != nil || int64(len(content)) > *remaining {
			return nil, billError("huifu_bill_archive_invalid", "汇付账单校验失败或解压数据超出上限", false)
		}
		*remaining -= int64(len(content))
		rows, err := p.parseTradeCSV(ctx, content, strings.TrimSpace(merchant), date)
		if err != nil {
			return nil, err
		}
		records = append(records, rows...)
		files++
		if len(records) > huifuBillRecordLimit {
			return nil, billError("huifu_bill_too_large", "汇付账单交易数量超出处理上限", false)
		}
	}
	if files == 0 {
		return nil, billError("huifu_bill_archive_invalid", "汇付账单不包含 CSV 数据", false)
	}
	return records, nil
}

func billCell(value string) string {
	return strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(value), "`'"))
}

// Column names and req_seq_id/hf_seq_id mappings come from Huifu's official
// trade CSV template. Refunds and other payment methods are not paid orders.
func (p *HuifuJspayProvider) parseTradeCSV(ctx context.Context, content []byte, merchant string, date time.Time) ([]BillRecord, error) {
	if !utf8.Valid(content) {
		var err error
		content, err = simplifiedchinese.GB18030.NewDecoder().Bytes(content)
		if err != nil || bytes.Contains(content, []byte("\ufffd")) {
			return nil, billError("huifu_bill_encoding_invalid", "汇付账单编码无效", false)
		}
	}
	content = bytes.TrimPrefix(content, []byte{0xef, 0xbb, 0xbf})
	reader := csv.NewReader(strings.NewReader(strings.ReplaceAll(string(content), "\r\r\n", "\n")))
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if err != nil {
		return nil, billError("huifu_bill_csv_invalid", "汇付账单缺少表头", false)
	}
	columns := map[string]int{}
	for i, name := range header {
		name = billCell(name)
		if name == "" {
			continue
		}
		if _, exists := columns[name]; exists {
			return nil, billError("huifu_bill_csv_invalid", "汇付账单存在重复列名", false)
		}
		columns[name] = i
	}
	for _, name := range []string{"商户号", "汇付订单号", "请求流水号", "外部订单号", "交易类型", "交易方式", "交易金额", "交易状态", "交易日期", "交易完成时间"} {
		if _, exists := columns[name]; !exists {
			return nil, billError("huifu_bill_csv_invalid", "汇付账单缺少必要列："+name, false)
		}
	}
	records := []BillRecord{}
	for line := 0; ; line++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil || line > 500000 {
			return nil, billError("huifu_bill_csv_invalid", "汇付账单 CSV 损坏或行数超限", false)
		}
		cell := func(name string) string {
			if i, ok := columns[name]; ok && i < len(row) {
				return billCell(row[i])
			}
			return ""
		}
		if len(row) == 0 || strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		if len(row) != len(header) {
			return nil, billError("huifu_bill_csv_invalid", "汇付账单数据列数不匹配", false)
		}
		if cell("商户号") != merchant {
			return nil, billError("huifu_bill_identity_mismatch", "汇付交易记录商户不匹配", false)
		}
		if cell("交易日期") != date.Format("20060102") {
			return nil, billError("huifu_bill_date_mismatch", "汇付交易记录日期不匹配", false)
		}
		if cell("交易状态") != "成功" {
			if cell("交易状态") == "失败" {
				continue
			}
			return nil, billError("huifu_bill_csv_invalid", "汇付交易记录状态未识别", false)
		}
		if cell("交易类型") != "消费" {
			continue
		}
		way := cell("交易方式")
		if p.tradeType() == huifuTradeTypeAlipayNative && way != "支付宝正扫" && way != "直连支付宝正扫" {
			continue
		}
		if p.tradeType() == huifuTradeTypeWechatNative && way != "微信正扫" && way != "直连微信正扫" {
			continue
		}
		order, external, trade := cell("请求流水号"), cell("外部订单号"), cell("汇付订单号")
		if order == "" {
			order = external
		}
		if order == "" || trade == "" || (external != "" && external != order) {
			return nil, billError("huifu_bill_csv_invalid", "汇付交易记录缺少或存在冲突的订单标识", false)
		}
		amount, err := parseYuanToFen(cell("交易金额"))
		if err != nil || amount <= 0 {
			return nil, billError("huifu_bill_csv_invalid", "汇付交易金额无效", false)
		}
		paidAt := time.Time{}
		for _, name := range []string{"支付完成时间", "交易完成时间"} {
			for _, layout := range []string{"20060102150405", "2006-01-02 15:04:05", "2006/1/2 15:04:05", "2006/1/2 15:04"} {
				if parsed, err := time.ParseInLocation(layout, cell(name), huifuLocation()); err == nil {
					paidAt = parsed
					break
				}
			}
			if !paidAt.IsZero() {
				break
			}
		}
		if paidAt.IsZero() {
			return nil, billError("huifu_bill_csv_invalid", "汇付交易完成时间无效", false)
		}
		records = append(records, BillRecord{MerchantOrderNo: order, ProviderTradeNo: trade, ProviderStatus: "S", AmountFen: amount, Currency: "CNY", PaidAt: paidAt})
		if len(records) > huifuBillRecordLimit {
			return nil, billError("huifu_bill_too_large", "汇付账单交易数量超出处理上限", false)
		}
	}
	return records, nil
}
