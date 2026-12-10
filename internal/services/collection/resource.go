package collection

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/algolia/terraform-provider-algolia/internal/algoliaerr"
	"github.com/algolia/terraform-provider-algolia/internal/deletionprotection"
	providertypes "github.com/algolia/terraform-provider-algolia/internal/types"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                     = &collectionResource{}
	_ resource.ResourceWithImportState      = &collectionResource{}
	_ resource.ResourceWithConfigValidators = &collectionResource{}
)

type collectionResource struct {
	client *Client
}

func NewResource() resource.Resource {
	return &collectionResource{}
}

func (r *collectionResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_collection"
}

func (r *collectionResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = collectionResourceSchema()
}

func (r *collectionResource) ConfigValidators(_ context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{maxFiltersValidator{}}
}

func (r *collectionResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	data, ok := req.ProviderData.(*providertypes.ProviderData)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *providertypes.ProviderData, got: %T", req.ProviderData),
		)
		return
	}

	r.client = NewClient(data.AppID, data.APIKey, "Algolia Collections"+data.UserAgentSuffix)
}

func (r *collectionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan CollectionResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating collection", map[string]interface{}{"name": plan.Name.ValueString(), "index_name": plan.IndexName.ValueString()})

	apiReq, diags := expandCreate(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.UpsertCollection(ctx, apiReq)
	if err != nil {
		title, detail := algoliaerr.Object("collection", plan.Name.ValueString()).In("index", plan.IndexName.ValueString()).Message(algoliaerr.Create, err)
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode >= 500 {
			detail += "\n\nThe Collection may have been saved before this error. Before retrying, check the index in the dashboard. Only import it using <index_name>/<collection_uuid> if you confirm this apply created it."
		}
		resp.Diagnostics.AddError(title, detail)
		return
	}

	resp.Diagnostics.Append(hydrateCollectionResourceState(ctx, apiResp, plan.Commit, plan.DeletionProtection, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *collectionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state CollectionResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	tflog.Debug(ctx, "Reading collection", map[string]interface{}{"id": id})

	apiResp, err := r.client.GetCollection(ctx, id)
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == 404 {
			tflog.Warn(ctx, "Collection not found; removing from state", map[string]interface{}{"id": id})
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(algoliaerr.Object("collection", id).Message(algoliaerr.Read, err))
		return
	}

	// GET /collections/{id} omits indexName; preserve the value from prior
	// state so we don't trigger RequiresReplace on every refresh.
	if apiResp.IndexName == "" {
		apiResp.IndexName = state.IndexName.ValueString()
	}

	resp.Diagnostics.Append(hydrateCollectionResourceState(ctx, apiResp, state.Commit, state.DeletionProtection, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *collectionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan CollectionResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state CollectionResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := plan.ID.ValueString()
	tflog.Debug(ctx, "Updating collection", map[string]interface{}{"id": id})

	apiReq, diags := expandUpdate(ctx, &state, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Local changes, including omitted versus explicitly empty selections,
	// must not queue publication of pending changes on the index.
	priorConditions, diags := expandConditions(ctx, state.Conditions)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if reflect.DeepEqual(apiReq.Conditions, priorConditions) && len(apiReq.Add) == 0 && len(apiReq.Remove) == 0 &&
		collectionTrim(plan.Name.ValueString()) == collectionTrim(state.Name.ValueString()) && plan.Commit.Equal(state.Commit) &&
		(apiReq.Description == nil || plan.Description.Equal(state.Description)) {
		state.Name = plan.Name
		state.Records = plan.Records
		state.Conditions = plan.Conditions
		state.DeletionProtection = plan.DeletionProtection
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}

	apiResp, err := r.client.UpsertCollection(ctx, apiReq)
	if err != nil {
		resp.Diagnostics.AddError(algoliaerr.Object("collection", id).Message(algoliaerr.Update, err))
		return
	}

	resp.Diagnostics.Append(hydrateCollectionResourceState(ctx, apiResp, plan.Commit, plan.DeletionProtection, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *collectionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state CollectionResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()

	if deletionprotection.Enabled(state.DeletionProtection) {
		resp.Diagnostics.Append(deletionprotection.Refuse(fmt.Sprintf("collection %q", id)))
		return
	}

	tflog.Debug(ctx, "Deleting collection", map[string]interface{}{"id": id})

	commit := commitValue(state.Commit).ValueBool()
	message, err := r.client.DeleteCollection(ctx, id, &DeleteRequest{Commit: &commit})
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == 404 {
			return
		}
		resp.Diagnostics.AddError(algoliaerr.Object("collection", id).Message(algoliaerr.Delete, err))
		return
	}
	if commit && strings.Contains(message, "not committed") {
		resp.Diagnostics.AddWarning("Collection deleted but not published", fmt.Sprintf("%s Ask an index owner to publish pending Collections changes on index %q. Running terraform destroy again will not retry publication.", message, state.IndexName.ValueString()))
	}
}

func (r *collectionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	indexName, id, err := parseCollectionImportID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", err.Error())
		return
	}

	apiResp, err := r.client.GetCollection(ctx, id)
	if err == nil {
		err = r.client.verifyIndex(ctx, indexName, apiResp)
	}
	if err != nil {
		resp.Diagnostics.AddError(algoliaerr.Object("collection", id).In("index", indexName).Message(algoliaerr.Import, err))
		return
	}

	apiResp.IndexName = indexName

	var state CollectionResourceModel
	resp.Diagnostics.Append(hydrateImportedCollectionResourceState(ctx, apiResp, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
