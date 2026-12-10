package collection

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestDeleteReportsUncommittedDeletion(t *testing.T) {
	for _, tc := range []struct {
		message string
		warn    bool
	}{
		{`Collection with id "test" deleted.`, false},
		{`Collection with id "test" deleted, but not committed.`, true},
	} {
		t.Run(tc.message, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodDelete {
					t.Errorf("unexpected method %s", r.Method)
				}
				_ = json.NewEncoder(w).Encode(map[string]string{"message": tc.message})
			}))
			defer server.Close()
			client := NewClient("test", "test", "test")
			client.baseURL = server.URL
			state := tfsdk.State{Schema: collectionResourceSchema()}
			model := CollectionResourceModel{
				ID: types.StringValue("test"), IndexName: types.StringValue("products"), Commit: types.BoolValue(true), DeletionProtection: types.BoolValue(false),
				Records: types.SetNull(types.StringType), Conditions: types.ObjectNull(conditionsAttrTypes),
			}
			if d := state.Set(t.Context(), &model); d.HasError() {
				t.Fatal(d)
			}
			var resp resource.DeleteResponse
			(&collectionResource{client: client}).Delete(t.Context(), resource.DeleteRequest{State: state}, &resp)
			if resp.Diagnostics.HasError() || (resp.Diagnostics.WarningsCount() == 1) != tc.warn {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}
			if tc.warn && !strings.Contains(resp.Diagnostics[0].Detail(), `publish pending Collections changes on index "products"`) {
				t.Fatalf("warning did not identify the index to publish: %v", resp.Diagnostics)
			}
		})
	}
}

func TestLocalUpdatesDoNotPublish(t *testing.T) {
	ctx := t.Context()
	schema := collectionResourceSchema()
	state := tfsdk.State{Schema: schema}
	plan := tfsdk.Plan{Schema: schema}
	model := CollectionResourceModel{
		ID: types.StringValue("id"), Name: types.StringValue("Featured"), IndexName: types.StringValue("products"),
		Commit: types.BoolValue(true), DeletionProtection: types.BoolValue(true),
		Records: types.SetNull(types.StringType), Conditions: types.ObjectNull(conditionsAttrTypes),
		Description: types.StringValue("Existing description"),
	}
	if d := state.Set(ctx, &model); d.HasError() {
		t.Fatal(d)
	}
	model.DeletionProtection = types.BoolValue(false)
	model.Description = types.StringUnknown()
	if d := plan.Set(ctx, &model); d.HasError() {
		t.Fatal(d)
	}
	// No client: sending any request instead of a local state change fails the test.
	resp := resource.UpdateResponse{State: state}
	(&collectionResource{}).Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, &resp)
	resp.Diagnostics.Append(resp.State.Get(ctx, &model)...)
	if resp.Diagnostics.HasError() || !model.DeletionProtection.Equal(types.BoolValue(false)) || model.Description.ValueString() != "Existing description" {
		t.Fatalf("unexpected state after changing protection: %#v (%v)", model, resp.Diagnostics)
	}
	// Both representations select no records. Each change must save the
	// planned shape without invoking the Collections API.
	for _, empty := range []bool{true, false} {
		state = resp.State
		if empty {
			model.Records = types.SetValueMust(types.StringType, nil)
			model.Conditions = buildConditionsObject(t, ctx, nil, nil)
		} else {
			model.Records = types.SetNull(types.StringType)
			model.Conditions = types.ObjectNull(conditionsAttrTypes)
		}
		if d := plan.Set(ctx, &model); d.HasError() {
			t.Fatal(d)
		}
		resp = resource.UpdateResponse{State: state}
		(&collectionResource{}).Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, &resp)
		var got CollectionResourceModel
		resp.Diagnostics.Append(resp.State.Get(ctx, &got)...)
		if resp.Diagnostics.HasError() || !got.Records.Equal(model.Records) || !got.Conditions.Equal(model.Conditions) {
			t.Fatalf("expected planned selections; got %v, %v (%v)", got.Records, got.Conditions, resp.Diagnostics)
		}
	}

	model.Conditions = buildConditionsObject(t, ctx, [][]string{{"brand:Acme", "brand:Other"}}, nil)
	if d := state.Set(ctx, &model); d.HasError() {
		t.Fatal(d)
	}
	model.Name = types.StringValue(" Featured ")
	model.Conditions = buildConditionsObject(t, ctx, [][]string{{" brand:Acme ", "brand:Other"}}, nil)
	if d := plan.Set(ctx, &model); d.HasError() {
		t.Fatal(d)
	}
	resp = resource.UpdateResponse{State: state}
	(&collectionResource{}).Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, &resp)
	var got CollectionResourceModel
	resp.Diagnostics.Append(resp.State.Get(ctx, &got)...)
	if resp.Diagnostics.HasError() || !got.Name.Equal(model.Name) || !got.Conditions.Equal(model.Conditions) {
		t.Fatalf("whitespace-only update did not retain the plan: %v, %v (%v)", got.Name, got.Conditions, resp.Diagnostics)
	}
}

func TestCommitValue_DefaultsToTrue(t *testing.T) {
	if !commitValue(types.BoolNull()).ValueBool() {
		t.Error("null -> expected true")
	}
	if !commitValue(types.BoolUnknown()).ValueBool() {
		t.Error("unknown -> expected true")
	}
	if commitValue(types.BoolValue(false)).ValueBool() {
		t.Error("explicit false must be preserved")
	}
}

func TestHydrateImportedCollectionResourceState_EnablesDeletionProtection(t *testing.T) {
	ctx := context.Background()
	resp := &CollectionResponse{
		ID:        "coll-7",
		Name:      "imported",
		IndexName: "products",
		CreatedAt: "2026-04-01T00:00:00Z",
	}

	model := &CollectionResourceModel{}
	diags := hydrateImportedCollectionResourceState(ctx, resp, model)
	if diags.HasError() {
		t.Fatalf("unexpected diags: %v", diags.Errors())
	}

	if model.DeletionProtection.IsNull() || !model.DeletionProtection.ValueBool() {
		t.Errorf("expected deletion_protection=true after import, got %#v", model.DeletionProtection)
	}
	if model.Commit.IsNull() || !model.Commit.ValueBool() {
		t.Errorf("expected commit=true after import, got %#v", model.Commit)
	}
}

func TestHydrateCollectionResourceState_PreservesLocalFlags(t *testing.T) {
	ctx := context.Background()
	resp := &CollectionResponse{
		ID:        "coll-8",
		Name:      "preserved",
		IndexName: "products",
		CreatedAt: "2026-04-01T00:00:00Z",
	}

	model := &CollectionResourceModel{}
	diags := hydrateCollectionResourceState(ctx, resp, types.BoolValue(false), types.BoolValue(false), model)
	if diags.HasError() {
		t.Fatalf("unexpected diags: %v", diags.Errors())
	}

	if model.Commit.ValueBool() {
		t.Errorf("expected commit=false to be preserved, got true")
	}
	if model.DeletionProtection.ValueBool() {
		t.Errorf("expected deletion_protection=false to be preserved, got true")
	}
}

func TestParseCollectionImportID(t *testing.T) {
	cases := []struct {
		name      string
		id        string
		wantIndex string
		wantID    string
		wantErr   bool
	}{
		{"well-formed", "products/448d21ab-5498-47b6-a67e-d284baee65ba", "products", "448d21ab-5498-47b6-a67e-d284baee65ba", false},
		{"uppercase UUID", "products/448D21AB-5498-47B6-A67E-D284BAEE65BA", "products", "448d21ab-5498-47b6-a67e-d284baee65ba", false},
		{"invalid UUID", "products/not-a-uuid", "", "", true},
		{"empty string", "", "", "", true},
		{"no separator", "just-a-uuid", "", "", true},
		{"leading slash", "/uuid", "", "", true},
		{"trailing slash", "products/", "", "", true},
		{"only slash", "/", "", "", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			idx, id, err := parseCollectionImportID(tc.id)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got idx=%q id=%q", idx, id)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if idx != tc.wantIndex {
				t.Errorf("index: got %q, want %q", idx, tc.wantIndex)
			}
			if id != tc.wantID {
				t.Errorf("id: got %q, want %q", id, tc.wantID)
			}
		})
	}
}
