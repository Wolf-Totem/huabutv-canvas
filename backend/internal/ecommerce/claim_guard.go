package ecommerce

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"huabutv/backend/internal/model"
)

// UnverifiedClaimMarker separates the page prompt from the appended
// exclusion note; the web client checks claims only before this marker.
const UnverifiedClaimMarker = "以下商品主张未经核实"

// ClaimEvidence carries the seller-verified text fields used to ground page claims.
type ClaimEvidence struct {
	Claims         string
	Materials      string
	Specifications string
	Description    string
	Dimensions     string
	Packaging      string
	ProductName    string
	SkuClaims      string
	SkuSpec        string
	SkuPackaging   string
}

// UngroundedClaim locates one unsupported claim in a page field.
type UngroundedClaim struct {
	Field   int // 0 prompt, 1 copy, 2 verifiedClaims
	Start   int
	End     int
	Message string
}

var claimPatterns = []struct {
	label   string
	pattern *regexp.Regexp
	hard    bool
}{
	{"具体材质", regexp.MustCompile(`(?i)真皮|真鳄鱼皮|纯金|不锈钢|\bleather\b|\bstainless\s+steel\b|\bsolid\s+gold\b`), false},
	{"认证", regexp.MustCompile(`(?i)(?:FDA|CE|FCC|RoHS|3C|CCC)\s*(?:认证|certified|approved|certification)|(?:通过|获得).{0,8}(?:认证|检测)|权威检测|国家认证`), true},
	{"防水或防护等级", regexp.MustCompile(`(?i)防水|\bwaterproof\b|\bwater[-\s]resistant\b|\bIPX?[0-9]{1,2}\b`), false},
	{"降噪功能", regexp.MustCompile(`(?i)主动降噪|自适应降噪|\bANC\b|active\s+noise\s+cancel(?:l)?ing`), false},
	{"健康或安全功效", regexp.MustCompile(`(?i)抗菌|抑菌|无毒|食品级|医用级|不含\s*BPA|\bBPA[-\s]*free\b|临床验证|防过敏|绝对安全|治疗|治愈|预防疾病`), true},
	{"未证实的功能", regexp.MustCompile(`(?i)防胀气|防漏|低延迟|低时延`), false},
	{"容量", regexp.MustCompile(`(?i)[0-9]+(?:\.[0-9]+)?\s*(?:ml\b|毫升|升|l\b)`), false},
	{"蓝牙版本", regexp.MustCompile(`(?i)(?:蓝牙|bluetooth)\s*(?:版本|v)?\s*[0-9]+(?:\.[0-9]+)?`), false},
	{"续航时长", regexp.MustCompile(`(?i)(?:续航|播放时长|待机)\s*(?:达|约|长达)?\s*[0-9]+(?:\.[0-9]+)?\s*(?:小时|hours?|h\b)|[0-9]+(?:\.[0-9]+)?\s*(?:小时|hours?|h\b)\s*(?:的)?(?:长)?续航`), false},
}

var specificMaterialPattern = regexp.MustCompile(`(?i)硅胶|聚丙烯|聚碳酸酯|玻璃|纯棉|聚酯|塑料|\bsilicone\b|\bpolypropylene\b|\bpolycarbonate\b`)

func materialRefersToProduct(text string, start int) bool {
	prefix := text[:start]
	if at := strings.LastIndexAny(prefix, "，,。；;！？!?\n"); at >= 0 {
		_, size := utf8.DecodeRuneInString(prefix[at:])
		prefix = prefix[at+size:]
	}
	runes := []rune(prefix)
	if len(runes) > 24 {
		prefix = string(runes[len(runes)-24:])
	}
	prefix = strings.ToLower(prefix)
	for _, subject := range []string{"商品", "产品", "瓶身", "瓶体", "奶嘴", "瓶盖", "机身", "外壳", "面料", "product", "bottle", "nipple", "device", "body"} {
		if strings.Contains(prefix, subject) {
			return true
		}
	}
	return false
}

// NormalizeClaim strips intra-line whitespace and lowercases for evidence matching.
func NormalizeClaim(value string) string {
	return strings.ToLower(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) && r != '\n' {
			return -1
		}
		return r
	}, value))
}

// ClaimIsNegated reports whether the phrase immediately preceding start negates the claim.
func ClaimIsNegated(text string, start int) bool {
	prefix := text[:start]
	if at := strings.LastIndexAny(prefix, "，,。；;！？!?\n"); at >= 0 {
		_, size := utf8.DecodeRuneInString(prefix[at:])
		prefix = prefix[at+size:]
	}
	for _, sep := range []string{"但是", "然而", "不过", "而是", "并且", "同时", "而且", "然后", "另外", "仍然", "但"} {
		if at := strings.LastIndex(prefix, sep); at >= 0 {
			prefix = prefix[at+len(sep):]
		}
	}
	runes := []rune(prefix)
	if len(runes) > 48 {
		prefix = string(runes[len(runes)-48:])
	}
	prefix = strings.ToLower(prefix)
	for _, negation := range []string{"禁止", "不得", "不要", "不应", "不可", "不允许", "切勿", "未确认", "未获得", "不宣称", "不支持", "不具备", "未配备", "不含有", "没有", "do not", "does not", "must not", "don't", "avoid", "never"} {
		if strings.Contains(prefix, negation) {
			return true
		}
	}
	trimmed := strings.TrimSpace(prefix)
	return strings.HasSuffix(trimmed, "不") || strings.HasSuffix(trimmed, "无") || strings.HasSuffix(trimmed, "without")
}

// ClaimHasEvidence checks whether claim appears positively (not negated) in evidence.
func ClaimHasEvidence(evidence, claim string) bool {
	if claim == "" {
		return false
	}
	for offset := 0; offset < len(evidence); {
		at := strings.Index(evidence[offset:], claim)
		if at < 0 {
			return false
		}
		at += offset
		if !ClaimIsNegated(evidence, at) {
			return true
		}
		offset = at + len(claim)
	}
	return false
}

// BuildEvidenceText normalizes all seller-supplied evidence fields into one lookup string.
func BuildEvidenceText(ev ClaimEvidence) string {
	parts := []string{ev.Claims, ev.Materials, ev.Specifications, ev.Description, ev.Dimensions, ev.Packaging, ev.ProductName}
	if ev.SkuClaims != "" || ev.SkuSpec != "" || ev.SkuPackaging != "" {
		parts = append(parts, ev.SkuClaims, ev.SkuSpec, ev.SkuPackaging)
	}
	return NormalizeClaim(strings.Join(parts, "\n"))
}

// FindClaim returns the first unsupported claim in a page. When hardOnly is true,
// only advertising red lines (certifications, health/medical promises) are checked.
func FindClaim(evidence ClaimEvidence, plan model.EcommercePlan, page model.EcommercePlanTask, index int, hardOnly bool) (UngroundedClaim, bool) {
	verified := BuildEvidenceText(evidence)
	fields := []string{page.Prompt, page.Copy, page.VerifiedClaims}
	for field, text := range fields {
		for _, check := range claimPatterns {
			if hardOnly && !check.hard {
				continue
			}
			for _, loc := range check.pattern.FindAllStringIndex(text, -1) {
				if ClaimIsNegated(text, loc[0]) {
					continue
				}
				claim := NormalizeClaim(text[loc[0]:loc[1]])
				if claim != "" && !ClaimHasEvidence(verified, claim) {
					return UngroundedClaim{field, loc[0], loc[1], fmt.Sprintf("第%d页含未经用户资料证实的%s，请修改策划后重新报价", index+1, check.label)}, true
				}
			}
		}
	}
	if hardOnly {
		return UngroundedClaim{}, false
	}
	for field, text := range fields {
		for _, loc := range specificMaterialPattern.FindAllStringIndex(text, -1) {
			if ClaimIsNegated(text, loc[0]) || (field == 0 && !materialRefersToProduct(text, loc[0])) {
				continue
			}
			if !ClaimHasEvidence(verified, NormalizeClaim(text[loc[0]:loc[1]])) {
				return UngroundedClaim{field, loc[0], loc[1], fmt.Sprintf("第%d页含未经用户资料证实的具体材质，请修改策划后重新报价", index+1)}, true
			}
		}
	}
	for _, uncertain := range plan.UncertainFacts {
		value := strings.TrimSpace(uncertain)
		if len([]rune(value)) < 2 {
			continue
		}
		switch strings.ToLower(value) {
		case "材质", "材料", "容量", "规格", "认证", "功能", "性能", "参数", "material", "capacity", "certification", "specification", "function":
			continue
		}
		for field, text := range fields {
			for offset := 0; offset < len(text); {
				at := strings.Index(text[offset:], value)
				if at < 0 {
					break
				}
				at += offset
				if !ClaimIsNegated(text, at) && !ClaimHasEvidence(verified, NormalizeClaim(value)) {
					return UngroundedClaim{field, at, at + len(value), fmt.Sprintf("第%d页使用了待确认的商品信息，请修改策划后重新报价", index+1)}, true
				}
				offset = at + len(value)
			}
		}
	}
	return UngroundedClaim{}, false
}

// GroundPageClaims removes unsupported hard claims from page fields and records
// an exclusion note after UnverifiedClaimMarker so image models do not draw them.
func GroundPageClaims(evidence ClaimEvidence, plan model.EcommercePlan, page *model.EcommercePlanTask, index int) []string {
	removed := []string{}
	if at := strings.Index(page.Prompt, UnverifiedClaimMarker); at >= 0 {
		page.Prompt = strings.TrimSpace(page.Prompt[:at])
	}
	for attempts := 0; attempts < 40; attempts++ {
		found, ok := FindClaim(evidence, plan, *page, index, true)
		if !ok {
			break
		}
		fields := []*string{&page.Prompt, &page.Copy, &page.VerifiedClaims}
		text := *fields[found.Field]
		removed = append(removed, strings.TrimSpace(text[found.Start:found.End]))
		if found.Field == 1 {
			*fields[1] = DropCopyClaim(text, found.Start, found.End)
		} else {
			*fields[found.Field] = text[:found.Start] + text[found.End:]
		}
	}
	if len(removed) > 0 {
		unique := UniqueStrings(removed)
		page.Prompt = strings.TrimSpace(page.Prompt) + "\n" + UnverifiedClaimMarker + "，不得写进画面文字或作为功能宣称：" + strings.Join(unique, "、") + "。"
		page.NegativePrompt = strings.TrimSpace(page.NegativePrompt + "\n未经核实的宣称：" + strings.Join(unique, "、"))
	}
	return removed
}

// DropCopyClaim removes the copy line holding a claim unless it is the headline or only line.
func DropCopyClaim(copyText string, start, end int) string {
	lineStart := strings.LastIndex(copyText[:start], "\n") + 1
	lineEnd := strings.Index(copyText[end:], "\n")
	if lineEnd < 0 {
		lineEnd = len(copyText)
	} else {
		lineEnd += end
	}
	after := ""
	if lineEnd < len(copyText) {
		after = copyText[lineEnd+1:]
	}
	result := strings.TrimRight(copyText[:lineStart], "\n")
	if after != "" {
		if result != "" {
			result += "\n"
		}
		result += after
	}
	if lineStart == 0 || strings.TrimSpace(result) == "" {
		return strings.TrimSpace(copyText[:start] + copyText[end:])
	}
	return result
}

// InferredClaims lists unsupported soft claims so sellers can review them before publishing.
func InferredClaims(evidence ClaimEvidence, page model.EcommercePlanTask) []string {
	verified := BuildEvidenceText(evidence)
	found := []string{}
	for _, text := range []string{page.Copy, page.VerifiedClaims} {
		for _, check := range claimPatterns {
			if check.hard {
				continue
			}
			for _, loc := range check.pattern.FindAllStringIndex(text, -1) {
				claim := strings.TrimSpace(text[loc[0]:loc[1]])
				if !ClaimIsNegated(text, loc[0]) && !ClaimHasEvidence(verified, NormalizeClaim(claim)) {
					found = append(found, claim)
				}
			}
		}
		for _, loc := range specificMaterialPattern.FindAllStringIndex(text, -1) {
			claim := strings.TrimSpace(text[loc[0]:loc[1]])
			if !ClaimIsNegated(text, loc[0]) && !ClaimHasEvidence(verified, NormalizeClaim(claim)) {
				found = append(found, claim)
			}
		}
	}
	return UniqueStrings(found)
}

// UniqueStrings returns non-empty deduplicated strings in first-seen order.
func UniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}
