package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// Ensure provider defined types fully satisfy framework interfaces.
var _ resource.Resource = &DeploymentResource{}
var _ resource.ResourceWithImportState = &DeploymentResource{}

func NewDeploymentResource() resource.Resource {
	return &DeploymentResource{}
}

// DeploymentResource defines the resource implementation.
type DeploymentResource struct {
	client *kubernetes.Clientset
}

// ContainerModel describes a container in a pod spec.
type ContainerModel struct {
	Name  types.String `tfsdk:"name"`
	Image types.String `tfsdk:"image"`
	Ports types.List   `tfsdk:"ports"`
}

// ContainerPortModel describes a port exposed by a container.
type ContainerPortModel struct {
	ContainerPort types.Int64  `tfsdk:"container_port"`
	Protocol      types.String `tfsdk:"protocol"`
}

// DeploymentResourceModel describes the resource data model.
type DeploymentResourceModel struct {
	Name        types.String `tfsdk:"name"`
	Namespace   types.String `tfsdk:"namespace"`
	Labels      types.Map    `tfsdk:"labels"`
	Annotations types.Map    `tfsdk:"annotations"`
	Replicas    types.Int64  `tfsdk:"replicas"`
	Selector    types.Map    `tfsdk:"selector"`
	Containers  types.List   `tfsdk:"containers"`
	ID          types.String `tfsdk:"id"`
}

var containerPortAttrTypes = map[string]attr.Type{
	"container_port": types.Int64Type,
	"protocol":       types.StringType,
}

var containerAttrTypes = map[string]attr.Type{
	"name":  types.StringType,
	"image": types.StringType,
	"ports": types.ListType{ElemType: types.ObjectType{AttrTypes: containerPortAttrTypes}},
}

func (r *DeploymentResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_deployment"
}

func (r *DeploymentResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Kubernetes Deployment resource.",
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{
				MarkdownDescription: "Name of the deployment.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"namespace": schema.StringAttribute{
				MarkdownDescription: "Namespace in which to create the deployment. Defaults to `default`.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"labels": schema.MapAttribute{
				MarkdownDescription: "Map of string keys and values that can be used to organize and categorize the deployment.",
				Optional:            true,
				Computed:            true,
				ElementType:         types.StringType,
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"annotations": schema.MapAttribute{
				MarkdownDescription: "An unstructured key value map stored with the deployment.",
				Optional:            true,
				Computed:            true,
				ElementType:         types.StringType,
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"replicas": schema.Int64Attribute{
				MarkdownDescription: "Number of desired pod replicas. Defaults to 1.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"selector": schema.MapAttribute{
				MarkdownDescription: "A label selector to identify pods managed by this deployment.",
				Required:            true,
				ElementType:         types.StringType,
			},
			"containers": schema.ListNestedAttribute{
				MarkdownDescription: "List of containers belonging to the pod.",
				Required:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							MarkdownDescription: "Name of the container.",
							Required:            true,
						},
						"image": schema.StringAttribute{
							MarkdownDescription: "Docker image name.",
							Required:            true,
						},
						"ports": schema.ListNestedAttribute{
							MarkdownDescription: "List of ports to expose from the container.",
							Optional:            true,
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"container_port": schema.Int64Attribute{
										MarkdownDescription: "Port number to expose on the container.",
										Required:            true,
									},
									"protocol": schema.StringAttribute{
										MarkdownDescription: "Protocol for the port. Defaults to `TCP`.",
										Optional:            true,
										Computed:            true,
									},
								},
							},
						},
					},
				},
			},
			"id": schema.StringAttribute{
				MarkdownDescription: "Unique identifier for this deployment (`namespace/name`).",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *DeploymentResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*kubernetes.Clientset)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *kubernetes.Clientset, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.client = client
}

func (r *DeploymentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data DeploymentResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	namespace := "default"
	if !data.Namespace.IsNull() && !data.Namespace.IsUnknown() {
		namespace = data.Namespace.ValueString()
	}

	deployment, diags := modelToDeployment(ctx, data, namespace)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := r.client.AppsV1().Deployments(namespace).Create(ctx, deployment, metav1.CreateOptions{})
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create deployment, got error: %s", err))
		return
	}

	resp.Diagnostics.Append(deploymentToModel(ctx, created, &data)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *DeploymentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data DeploymentResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	namespace := data.Namespace.ValueString()
	if namespace == "" {
		namespace = "default"
	}

	deployment, err := r.client.AppsV1().Deployments(namespace).Get(ctx, data.Name.ValueString(), metav1.GetOptions{})
	if err != nil {
		if errors.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read deployment, got error: %s", err))
		return
	}

	resp.Diagnostics.Append(deploymentToModel(ctx, deployment, &data)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *DeploymentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data DeploymentResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	namespace := data.Namespace.ValueString()
	if namespace == "" {
		namespace = "default"
	}

	deployment, diags := modelToDeployment(ctx, data, namespace)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	existing, err := r.client.AppsV1().Deployments(namespace).Get(ctx, data.Name.ValueString(), metav1.GetOptions{})
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read deployment before update, got error: %s", err))
		return
	}
	deployment.ResourceVersion = existing.ResourceVersion

	updated, err := r.client.AppsV1().Deployments(namespace).Update(ctx, deployment, metav1.UpdateOptions{})
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update deployment, got error: %s", err))
		return
	}

	resp.Diagnostics.Append(deploymentToModel(ctx, updated, &data)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *DeploymentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data DeploymentResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	namespace := data.Namespace.ValueString()
	if namespace == "" {
		namespace = "default"
	}

	err := r.client.AppsV1().Deployments(namespace).Delete(ctx, data.Name.ValueString(), metav1.DeleteOptions{})
	if err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete deployment, got error: %s", err))
		return
	}
}

func (r *DeploymentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Expected format: namespace/name
	namespace, name, err := parseID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", fmt.Sprintf("Expected format 'namespace/name', got: %s", req.ID))
		return
	}

	deployment, apiErr := r.client.AppsV1().Deployments(namespace).Get(ctx, name, metav1.GetOptions{})
	if apiErr != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to import deployment, got error: %s", apiErr))
		return
	}

	var data DeploymentResourceModel
	resp.Diagnostics.Append(deploymentToModel(ctx, deployment, &data)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// modelToDeployment converts a DeploymentResourceModel to a Kubernetes Deployment object.
func modelToDeployment(ctx context.Context, data DeploymentResourceModel, namespace string) (*appsv1.Deployment, diag.Diagnostics) {
	var diags diag.Diagnostics

	labels, d := toStringMap(ctx, data.Labels)
	diags.Append(d...)

	annotations, d := toStringMap(ctx, data.Annotations)
	diags.Append(d...)

	selector, d := toStringMap(ctx, data.Selector)
	diags.Append(d...)

	if diags.HasError() {
		return nil, diags
	}

	var replicas int32 = 1
	if !data.Replicas.IsNull() && !data.Replicas.IsUnknown() {
		replicas = int32(data.Replicas.ValueInt64())
	}

	containers, d := toContainers(ctx, data.Containers)
	diags.Append(d...)
	if diags.HasError() {
		return nil, diags
	}

	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:        data.Name.ValueString(),
			Namespace:   namespace,
			Labels:      labels,
			Annotations: annotations,
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{
				MatchLabels: selector,
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: selector,
				},
				Spec: corev1.PodSpec{
					Containers: containers,
				},
			},
		},
	}

	return deployment, diags
}

// deploymentToModel converts a Kubernetes Deployment to a DeploymentResourceModel.
func deploymentToModel(ctx context.Context, deployment *appsv1.Deployment, data *DeploymentResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	data.ID = types.StringValue(fmt.Sprintf("%s/%s", deployment.Namespace, deployment.Name))
	data.Name = types.StringValue(deployment.Name)
	data.Namespace = types.StringValue(deployment.Namespace)

	labelsValue, d := fromStringMap(ctx, deployment.Labels)
	diags.Append(d...)
	data.Labels = labelsValue

	annotationsValue, d := fromStringMap(ctx, deployment.Annotations)
	diags.Append(d...)
	data.Annotations = annotationsValue

	if deployment.Spec.Replicas != nil {
		data.Replicas = types.Int64Value(int64(*deployment.Spec.Replicas))
	} else {
		data.Replicas = types.Int64Value(1)
	}

	if deployment.Spec.Selector != nil {
		selectorValue, d := fromStringMap(ctx, deployment.Spec.Selector.MatchLabels)
		diags.Append(d...)
		data.Selector = selectorValue
	}

	containersValue, d := fromContainers(ctx, deployment.Spec.Template.Spec.Containers)
	diags.Append(d...)
	data.Containers = containersValue

	return diags
}

// toContainers converts a types.List to a slice of corev1.Container.
func toContainers(ctx context.Context, list types.List) ([]corev1.Container, diag.Diagnostics) {
	var diags diag.Diagnostics
	var containerModels []ContainerModel

	diags.Append(list.ElementsAs(ctx, &containerModels, false)...)
	if diags.HasError() {
		return nil, diags
	}

	containers := make([]corev1.Container, 0, len(containerModels))
	for _, cm := range containerModels {
		c := corev1.Container{
			Name:  cm.Name.ValueString(),
			Image: cm.Image.ValueString(),
		}

		if !cm.Ports.IsNull() && !cm.Ports.IsUnknown() {
			var portModels []ContainerPortModel
			diags.Append(cm.Ports.ElementsAs(ctx, &portModels, false)...)
			if diags.HasError() {
				return nil, diags
			}

			for _, pm := range portModels {
				protocol := corev1.ProtocolTCP
				if !pm.Protocol.IsNull() && pm.Protocol.ValueString() != "" {
					protocol = corev1.Protocol(pm.Protocol.ValueString())
				}
				c.Ports = append(c.Ports, corev1.ContainerPort{
					ContainerPort: int32(pm.ContainerPort.ValueInt64()),
					Protocol:      protocol,
				})
			}
		}

		containers = append(containers, c)
	}

	return containers, diags
}

// fromContainers converts a slice of corev1.Container to a types.List.
func fromContainers(ctx context.Context, containers []corev1.Container) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics

	containerType := types.ObjectType{AttrTypes: containerAttrTypes}
	containerObjs := make([]attr.Value, 0, len(containers))

	for _, c := range containers {
		portType := types.ObjectType{AttrTypes: containerPortAttrTypes}
		portObjs := make([]attr.Value, 0, len(c.Ports))

		for _, p := range c.Ports {
			portObj, d := types.ObjectValue(containerPortAttrTypes, map[string]attr.Value{
				"container_port": types.Int64Value(int64(p.ContainerPort)),
				"protocol":       types.StringValue(string(p.Protocol)),
			})
			diags.Append(d...)
			portObjs = append(portObjs, portObj)
		}

		portsList, d := types.ListValue(portType, portObjs)
		diags.Append(d...)

		containerObj, d := types.ObjectValue(containerAttrTypes, map[string]attr.Value{
			"name":  types.StringValue(c.Name),
			"image": types.StringValue(c.Image),
			"ports": portsList,
		})
		diags.Append(d...)
		containerObjs = append(containerObjs, containerObj)
	}

	list, d := types.ListValue(containerType, containerObjs)
	diags.Append(d...)

	return list, diags
}

// parseID splits "namespace/name" into namespace and name.
func parseID(id string) (string, string, error) {
	for i, c := range id {
		if c == '/' {
			return id[:i], id[i+1:], nil
		}
	}
	return "", "", fmt.Errorf("invalid id format: %s", id)
}
