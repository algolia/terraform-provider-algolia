package collection

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// MaxFilters caps the combined count of facet + numeric filter entries across a
// single collection. Mirrors the server-side MAX_FILTERS constant.
const MaxFilters = 50

var collectionIDRegex = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Names and facet filters use JavaScript String.trim() in the Collections API.
func collectionTrim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool {
		return (unicode.IsSpace(r) && r != '\u0085') || r == '\uFEFF'
	})
}

type validateAfterTrim struct{ validator.String }

func (v validateAfterTrim) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if isKnown(req.ConfigValue) {
		req.ConfigValue = types.StringValue(collectionTrim(req.ConfigValue.ValueString()))
	}
	v.String.ValidateString(ctx, req, resp)
}

// The API enforces string lengths in JavaScript UTF-16 code units.
type utf16LengthLimit int

func (limit utf16LengthLimit) Description(context.Context) string {
	return fmt.Sprintf("must contain 1 to %d UTF-16 code units", limit)
}

func (limit utf16LengthLimit) MarkdownDescription(ctx context.Context) string {
	return limit.Description(ctx)
}

func (limit utf16LengthLimit) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if !isKnown(req.ConfigValue) {
		return
	}
	length := 0
	for _, r := range req.ConfigValue.ValueString() {
		length += utf16.RuneLen(r)
	}
	if length < 1 || length > int(limit) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid string length", limit.Description(ctx))
	}
}

// A facet condition separates the attribute from a nonempty value with an
// unescaped colon. A leading minus sign negates the value.
var facetFilterRegex = regexp.MustCompile(`^(?:[^:\\]|\\.)+:(?:[^-].*|-.+)$`)

const numericOperand = `-?(?:\d+\.?\d*|\.\d+)`

// Spaces may occur inside an attribute, but the operator must touch its last
// character. Exclude JavaScript whitespace there, and don't interpret != as equality.
const numericAttributeEndExclusions = `:<>=\t-\r\p{Z}\x{FEFF}`

var numericFilterRegex = regexp.MustCompile(`^[^:<>=]*(?:[^` + numericAttributeEndExclusions + `](?::` + numericOperand + ` TO |[<>]=?)|[^!` + numericAttributeEndExclusions + `]=)` + numericOperand + `$`)

type maxFiltersValidator struct{}

func (maxFiltersValidator) Description(_ context.Context) string {
	return fmt.Sprintf("conditions may contain at most %d filters total (facet + numeric combined)", MaxFilters)
}

func (maxFiltersValidator) MarkdownDescription(ctx context.Context) string {
	return (maxFiltersValidator{}).Description(ctx)
}

func (maxFiltersValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var model CollectionResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &model)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !isKnown(model.Conditions) {
		return
	}

	var cond ConditionsModel
	resp.Diagnostics.Append(model.Conditions.As(ctx, &cond, basetypes.ObjectAsOptions{})...)
	if resp.Diagnostics.HasError() {
		return
	}

	n := countFilters(ctx, cond.FacetFilter) + countFilters(ctx, cond.NumericFilter)
	if n > MaxFilters {
		resp.Diagnostics.AddAttributeError(
			path.Root("conditions"),
			"Too many filters",
			fmt.Sprintf("conditions may contain at most %d filters total; got %d.", MaxFilters, n),
		)
	}
}

func countFilters(ctx context.Context, groups types.List) int {
	if groups.IsNull() || groups.IsUnknown() {
		return 0
	}
	var items []FilterGroupModel
	if diags := groups.ElementsAs(ctx, &items, false); diags.HasError() {
		return 0
	}
	total := 0
	for _, g := range items {
		if g.Filters.IsNull() || g.Filters.IsUnknown() {
			continue
		}
		total += len(g.Filters.Elements())
	}
	return total
}
