package oapi

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	fwschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/outscale/osc-sdk-go/services/osc/v3"
	"github.com/outscale/osc-sdk-go/v3/pkg/options"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/outscale/terraform-provider-outscale/internal/framework/fwhelpers"
	"github.com/outscale/terraform-provider-outscale/internal/framework/fwhelpers/to"
	"github.com/samber/lo"
)

type TagsModel struct {
	Tags types.Set `tfsdk:"tags"`
}

type TagsComputedModel struct {
	Tags types.List `tfsdk:"tags"`
}

type ResourceTag struct {
	Key   types.String `tfsdk:"key"`
	Value types.String `tfsdk:"value"`
}

func TagsSchemaFW() *fwschema.SetNestedBlock {
	return &fwschema.SetNestedBlock{
		Validators: []validator.Set{
			uniqueTagValidator{},
		},
		NestedObject: fwschema.NestedBlockObject{
			Attributes: map[string]fwschema.Attribute{
				"key": fwschema.StringAttribute{
					Required: true,
					Validators: []validator.String{
						stringvalidator.LengthAtLeast(1),
					},
				},
				"value": fwschema.StringAttribute{
					Optional: true,
					Computed: true,
				},
			},
		},
	}
}

func TagsSchemaComputedFW() *fwschema.ListAttribute {
	return &fwschema.ListAttribute{
		Computed: true,
		ElementType: types.ObjectType{
			AttrTypes: map[string]attr.Type{
				"key":   types.StringType,
				"value": types.StringType,
			},
		},
	}
}

func TagsSchemaSDK() *schema.Schema {
	return &schema.Schema{
		Type: schema.TypeSet,
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"key": {
					Type:     schema.TypeString,
					Optional: true,
					Computed: true,
				},
				"value": {
					Type:     schema.TypeString,
					Computed: true,
					Optional: true,
				},
			},
		},
		Optional: true,
	}
}

func TagsSchemaComputedSDK() *schema.Schema {
	return &schema.Schema{
		Type:     schema.TypeSet,
		Computed: true,
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"key": {
					Type:     schema.TypeString,
					Computed: true,
				},
				"value": {
					Type:     schema.TypeString,
					Computed: true,
				},
			},
		},
	}
}

type uniqueTagValidator struct{}

func (v uniqueTagValidator) Description(context.Context) string {
	return "Ensures Tag keys are unique"
}

func (v uniqueTagValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v uniqueTagValidator) ValidateSet(ctx context.Context, req validator.SetRequest, resp *validator.SetResponse) {
	if !fwhelpers.IsSet(req.ConfigValue) {
		return
	}

	tags, diag := to.Slice[ResourceTag](ctx, req.ConfigValue)
	resp.Diagnostics.Append(diag...)
	if resp.Diagnostics.HasError() {
		return
	}

	keys := lo.FilterMap(tags, func(tag ResourceTag, _ int) (string, bool) {
		// When using a terraform variable to define the key value, the value of the key is not known during all validation phases.
		// We filter them out in the current phase, as they will be validated later
		key := tag.Key.ValueString()

		return key, key != ""
	})
	duplicates := lo.FindDuplicates(keys)

	if len(duplicates) != 0 {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Duplicate Tag key",
			fmt.Sprintf("Tag keys must be unique. The following keys are duplicates: %v", duplicates),
		)
	}
}

var OAPITagAttrTypes = fwhelpers.GetAttrTypes(ResourceTag{})

func ComputedTagsNull() types.List {
	return types.ListNull(types.ObjectType{AttrTypes: OAPITagAttrTypes})
}

func TagsNull() types.Set {
	return types.SetNull(types.ObjectType{AttrTypes: OAPITagAttrTypes})
}

func createOAPITags(ctx context.Context, client *osc.Client, timeout time.Duration, tags []osc.ResourceTag, resourceId string) error {
	req := osc.CreateTagsRequest{
		ResourceIds: []string{resourceId},
		Tags:        tags,
	}
	_, err := client.CreateTags(ctx, req, options.WithRetryTimeout(timeout))

	return err
}

func createOAPITagsFW(ctx context.Context, client *osc.Client, timeout time.Duration, tagsSet types.Set, resourceId string) diag.Diagnostics {
	if fwhelpers.IsSet(tagsSet) {
		var diags diag.Diagnostics
		tagsModel, diag := to.Slice[ResourceTag](ctx, tagsSet)
		tags := expandOAPITagsFW(tagsModel)
		if diag.HasError() {
			return diag
		}

		err := createOAPITags(ctx, client, timeout, tags, resourceId)
		if err != nil {
			diags.AddError(
				"Unable to create tags",
				err.Error(),
			)
			return diags
		}
	}

	return nil
}

func createOAPITagsSDK(ctx context.Context, client *osc.Client, timeout time.Duration, d *schema.ResourceData) error {
	if tagsSchema, ok := d.GetOk("tags"); ok {
		set := tagsSchema.(*schema.Set)
		tags := expandOAPITagsSDK(set)
		resourceId := d.Id()

		err := createOAPITags(ctx, client, timeout, tags, resourceId)
		if err != nil {
			return fmt.Errorf("unable to create tags: %w", err)
		}
	}

	return nil
}

func updateOAPITags(ctx context.Context, client *osc.Client, timeout time.Duration, toCreate, toRemove []osc.ResourceTag, resourceId string) error {
	if len(toRemove) > 0 {
		_, err := client.DeleteTags(ctx, osc.DeleteTagsRequest{
			ResourceIds: []string{resourceId},
			Tags:        toRemove,
		}, options.WithRetryTimeout(timeout))
		if err != nil {
			return fmt.Errorf("unable to delete tags: %s", err.Error())
		}
	}
	if len(toCreate) > 0 {
		_, err := client.CreateTags(ctx, osc.CreateTagsRequest{
			ResourceIds: []string{resourceId},
			Tags:        toCreate,
		}, options.WithRetryTimeout(timeout))
		if err != nil {
			return fmt.Errorf("unable to create tags: %s", err.Error())
		}
	}

	return nil
}

func diffOAPITagsFW(ctx context.Context, oldSet, newSet types.Set) ([]osc.ResourceTag, []osc.ResourceTag, diag.Diagnostics) {
	var diags diag.Diagnostics

	oldTagsModel, diag := to.Slice[ResourceTag](ctx, oldSet)
	diags.Append(diag...)
	newTagsModel, diag := to.Slice[ResourceTag](ctx, newSet)
	diags.Append(diag...)
	if diag.HasError() {
		return nil, nil, diag
	}

	oldTags := expandOAPITagsFW(oldTagsModel)
	newTags := expandOAPITagsFW(newTagsModel)

	toCreate, toRemove := diffOAPITags(oldTags, newTags)
	return toCreate, toRemove, nil
}

func diffOAPITags(oldTags, newTags []osc.ResourceTag) ([]osc.ResourceTag, []osc.ResourceTag) {
	return lo.Difference(newTags, oldTags)
}

func updateOAPITagsSDK(ctx context.Context, client *osc.Client, timeout time.Duration, d *schema.ResourceData) error {
	if d.HasChange("tags") {
		oldRaw, newRaw := d.GetChange("tags")
		old := oldRaw.(*schema.Set)
		new := newRaw.(*schema.Set)
		create, remove := diffOAPITags(expandOAPITagsSDK(old), expandOAPITagsSDK(new))
		resourceId := d.Id()

		return updateOAPITags(ctx, client, timeout, create, remove, resourceId)
	}

	return nil
}

func updateOAPITagsFW(ctx context.Context, client *osc.Client, timeout time.Duration, oldSet, newSet types.Set, resourceId string) diag.Diagnostics {
	if oldSet.Equal(newSet) {
		return nil
	}
	var diags diag.Diagnostics

	create, remove, diag := diffOAPITagsFW(ctx, oldSet, newSet)
	diags.Append(diag...)
	if diags.HasError() {
		return diags
	}

	err := updateOAPITags(ctx, client, timeout, create, remove, resourceId)
	if err != nil {
		diags.AddError("Error updating tags", err.Error())
	}

	return diags
}

func flattenOAPITagsFW(ctx context.Context, tags []osc.ResourceTag) (types.Set, diag.Diagnostics) {
	tagsModel := lo.Map(tags, func(tag osc.ResourceTag, _ int) ResourceTag {
		return ResourceTag{
			Key:   to.String(tag.Key),
			Value: to.String(tag.Value),
		}
	})
	return types.SetValueFrom(ctx, types.ObjectType{AttrTypes: OAPITagAttrTypes}, tagsModel)
}

func flattenOAPIComputedTagsFW(ctx context.Context, tags []osc.ResourceTag) (types.List, diag.Diagnostics) {
	tagsModel := lo.Map(tags, func(tag osc.ResourceTag, _ int) ResourceTag {
		return ResourceTag{
			Key:   to.String(tag.Key),
			Value: to.String(tag.Value),
		}
	})
	return types.ListValueFrom(ctx, types.ObjectType{AttrTypes: OAPITagAttrTypes}, tagsModel)
}

func FlattenOAPITagsSDK(tags []osc.ResourceTag) []map[string]string {
	return lo.Map(tags, func(tag osc.ResourceTag, _ int) map[string]string {
		return map[string]string{
			"key":   tag.Key,
			"value": tag.Value,
		}
	})
}

func expandOAPITagsSDK(tags *schema.Set) []osc.ResourceTag {
	return lo.Map(tags.List(), func(v any, _ int) osc.ResourceTag {
		tag := v.(map[string]any)
		return osc.ResourceTag{
			Key:   tag["key"].(string),
			Value: tag["value"].(string),
		}
	})
}

func expandOAPITagsFW(tags []ResourceTag) []osc.ResourceTag {
	return lo.Map(tags, func(tag ResourceTag, _ int) osc.ResourceTag {
		return osc.ResourceTag{
			Key:   tag.Key.ValueString(),
			Value: tag.Value.ValueString(),
		}
	})
}

func oapiTagDescIgnored(t *osc.Tag) bool {
	filter := []string{"^outscale:"}
	for _, v := range filter {
		if r, _ := regexp.MatchString(v, t.Key); r {
			return true
		}
	}
	return false
}

func flattenOAPITagsDescSDK(tags []osc.Tag) []map[string]any {
	res := make([]map[string]any, len(tags))

	for i, t := range tags {
		if !oapiTagDescIgnored(&t) {
			res[i] = map[string]any{
				"key":           t.Key,
				"value":         t.Value,
				"resource_id":   t.ResourceId,
				"resource_type": t.ResourceType,
			}
		}
	}
	return res
}
