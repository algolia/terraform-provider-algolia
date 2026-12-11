package collection

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestCollectionNameLength(t *testing.T) {
	check := validateAfterTrim{utf16LengthLimit(100)}
	for _, tc := range []struct {
		value string
		valid bool
	}{
		{" " + strings.Repeat("界", 100) + " ", true},
		{strings.Repeat("🌱", 50), true},
		{strings.Repeat("🌱", 51), false},
		{" ", false},
	} {
		var resp validator.StringResponse
		check.ValidateString(t.Context(), validator.StringRequest{ConfigValue: types.StringValue(tc.value)}, &resp)
		if resp.Diagnostics.HasError() == tc.valid {
			t.Errorf("unexpected length validation for %q: %v", tc.value, resp.Diagnostics)
		}
	}
}

func TestNumericConditions(t *testing.T) {
	for _, filter := range []string{"price=1", "price>=-0.5", "price:-10 TO .5", "sale price<1000"} {
		if !numericFilterRegex.MatchString(filter) {
			t.Errorf("rejected %q", filter)
		}
	}
	for _, filter := range []string{"price!=0", "price<", "price:. TO 5", "price <1000", "price < 1000", "price\t=1", "price\u00a0:1 TO 5"} {
		if numericFilterRegex.MatchString(filter) {
			t.Errorf("accepted %q", filter)
		}
	}
}

func TestMaxFiltersValidator(t *testing.T) {
	ctx := t.Context()
	for _, total := range []int{50, 51} {
		facets := make([]string, total-1)
		for i := range facets {
			facets[i] = fmt.Sprintf("brand:%d", i)
		}
		model := CollectionResourceModel{
			Name:       types.StringValue("Featured"),
			IndexName:  types.StringValue("products"),
			Records:    types.SetNull(types.StringType),
			Conditions: buildConditionsObject(t, ctx, [][]string{facets}, [][]string{{"price>0"}}),
		}
		state := tfsdk.State{Schema: collectionResourceSchema()}
		if d := state.Set(ctx, &model); d.HasError() {
			t.Fatal(d)
		}
		req := resource.ValidateConfigRequest{Config: tfsdk.Config(state)}
		var resp resource.ValidateConfigResponse
		maxFiltersValidator{}.ValidateResource(ctx, req, &resp)
		if resp.Diagnostics.HasError() != (total > 50) {
			t.Errorf("%d filters: unexpected diagnostics: %v", total, resp.Diagnostics)
		}
	}
}
