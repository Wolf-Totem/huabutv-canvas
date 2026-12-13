package app

import (
	"huabutv/backend/internal/ecommerce"
	"huabutv/backend/internal/model"
)

const ecommerceUnverifiedClaimMarker = ecommerce.UnverifiedClaimMarker

type ecommerceUngroundedClaim = ecommerce.UngroundedClaim

func ecommerceClaimEvidenceForPage(draft EcommerceDraft, page model.EcommercePlanTask) ecommerce.ClaimEvidence {
	ev := ecommerce.ClaimEvidence{
		Claims:         draft.Claims,
		Materials:      draft.Materials,
		Specifications: draft.Specifications,
		Description:    draft.Description,
		Dimensions:     draft.Dimensions,
		Packaging:      draft.Packaging,
		ProductName:    draft.ProductName,
	}
	for _, sku := range draft.Skus {
		if sku.ID == page.SkuID && page.SkuID != "" {
			ev.SkuClaims = sku.Claims
			ev.SkuSpec = sku.Spec
			ev.SkuPackaging = sku.Packaging
			break
		}
	}
	return ev
}

func normalizeEcommerceClaim(value string) string {
	return ecommerce.NormalizeClaim(value)
}

func ecommerceClaimIsNegated(text string, start int) bool {
	return ecommerce.ClaimIsNegated(text, start)
}

func ecommerceClaimHasEvidence(evidence, claim string) bool {
	return ecommerce.ClaimHasEvidence(evidence, claim)
}

func ecommercePageEvidence(draft EcommerceDraft, page model.EcommercePlanTask) string {
	return ecommerce.BuildEvidenceText(ecommerceClaimEvidenceForPage(draft, page))
}

func findUngroundedEcommerceClaim(draft EcommerceDraft, plan model.EcommercePlan, page model.EcommercePlanTask, index int) (ecommerceUngroundedClaim, bool) {
	return findEcommerceClaim(draft, plan, page, index, false)
}

func findEcommerceClaim(draft EcommerceDraft, plan model.EcommercePlan, page model.EcommercePlanTask, index int, hardOnly bool) (ecommerceUngroundedClaim, bool) {
	return ecommerce.FindClaim(ecommerceClaimEvidenceForPage(draft, page), plan, page, index, hardOnly)
}

func validateEcommercePageClaims(draft EcommerceDraft, plan model.EcommercePlan, page model.EcommercePlanTask, index int) error {
	if found, ok := findUngroundedEcommerceClaim(draft, plan, page, index); ok {
		return BadAuthRequest(found.Message)
	}
	return nil
}

func groundEcommercePageClaims(draft EcommerceDraft, plan model.EcommercePlan, page *model.EcommercePlanTask, index int) []string {
	return ecommerce.GroundPageClaims(ecommerceClaimEvidenceForPage(draft, *page), plan, page, index)
}

func ecommerceDropCopyClaim(copyText string, start, end int) string {
	return ecommerce.DropCopyClaim(copyText, start, end)
}

func ecommerceInferredClaims(draft EcommerceDraft, page model.EcommercePlanTask) []string {
	return ecommerce.InferredClaims(ecommerceClaimEvidenceForPage(draft, page), page)
}

func ecommerceUniqueStrings(values []string) []string {
	return ecommerce.UniqueStrings(values)
}
