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
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/kubernetes"
)

// Ensure provider defined types fully satisfy framework interfaces.
var _ resource.Resource = &ServiceResource{}
var _ resource.ResourceWithImportState = &ServiceResource{}

func NewServiceResource() resource.Resource {
	return &ServiceResource{}
}

// ServiceResource defines the resource implementation.
type ServiceResource struct {
	client *kubernetes.Clientset
}

// ServicePortModel describes a port exposed by a service.
type ServicePortModel struct {
	Name       types.String `tfsdk:"name"`
	Port       types.Int64  `tfsdk:"port"`
	TargetPort types.Int64  `tfsdk:"target_port"`
	Protocol   types.String `tfsdk:"protocol"`
	NodePort   types.Int64  `tfsdk:"node_port"`
}

// ServiceResourceModel describes the resource data model.
type ServiceResourceModel struct {
	Name        types.String `tfsdk:"name"`
	Namespace   types.String `tfsdk:"namespace"`
	Labels      types.Map    `tfsdk:"labels"`
	Annotations types.Map    `tfsdk:"annotations"`
	Selector    types.Map    `tfsdk:"selector"`
	Type        types.String `tfsdk:"type"`
	Ports       types.List   `tfsdk:"ports"`
	ClusterIP   types.String `tfsdk:"cluster_ip"`
	ID          types.String `tfsdk:"id"`
}

var servicePortAttrTypes = map[string]attr.Type{
	"name":        types.StringType,
	"port":        types.Int64Type,
	"target_port": types.Int64Type,
	"protocol":    types.StringType,
	"node_port":   types.Int64Type,
}

func (r *ServiceResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_service"
}

func (r *ServiceResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Kubernetes Service resource.",
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{
				MarkdownDescription: "Name of the service.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"namespace": schema.StringAttribute{
				MarkdownDescription: "Namespace in which to create the service. Defaults to `default`.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"labels": schema.MapAttribute{
				MarkdownDescription: "Map of string keys and values used to organize and categorize the service.",
				Optional:            true,
				Computed:            true,
				ElementType:         types.StringType,
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"annotations": schema.MapAttribute{
				MarkdownDescription: "An unstructured key value map stored with the service.",
				Optional:            true,
				Computed:            true,
				ElementType:         types.StringType,
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"selector": schema.MapAttribute{
				MarkdownDescription: "Route service traffic to pods with label keys and values matching this selector.",
				Optional:            true,
				Computed:            true,
				ElementType:         types.StringType,
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"type": schema.StringAttribute{
				MarkdownDescription: "Type of service. One of `ClusterIP`, `NodePort`, `LoadBalancer`, or `ExternalName`. Defaults to `ClusterIP`.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"ports": schema.ListNestedAttribute{
				MarkdownDescription: "List of ports that are exposed by this service.",
				Required:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							MarkdownDescription: "Name of this port within the service.",
							Optional:            true,
							Computed:            true,
						},
						"port": schema.Int64Attribute{
							MarkdownDescription: "Port number exposed on the service.",
							Required:            true,
						},
						"target_port": schema.Int64Attribute{
							MarkdownDescription: "Port number to access on the pods targeted by the service.",
							Optional:            true,
							Computed:            true,
							PlanModifiers: []planmodifier.Int64{
								int64planmodifier.UseStateForUnknown(),
							},
						},
						"protocol": schema.StringAttribute{
							MarkdownDescription: "Protocol for this port. Defaults to `TCP`.",
							Optional:            true,
							Computed:            true,
						},
						"node_port": schema.Int64Attribute{
							MarkdownDescription: "Port on each node on which this service is exposed (only for NodePort and LoadBalancer types).",
							Optional:            true,
							Computed:            true,
							PlanModifiers: []planmodifier.Int64{
								int64planmodifier.UseStateForUnknown(),
							},
						},
					},
				},
			},
			"cluster_ip": schema.StringAttribute{
				MarkdownDescription: "IP address of the service (assigned by the cluster).",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"id": schema.StringAttribute{
				MarkdownDescription: "Unique identifier for this service (`namespace/name`).",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *ServiceResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *ServiceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data ServiceResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	namespace := "default"
	if !data.Namespace.IsNull() && !data.Namespace.IsUnknown() {
		namespace = data.Namespace.ValueString()
	}

	svc, diags := modelToService(ctx, data, namespace)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := r.client.CoreV1().Services(namespace).Create(ctx, svc, metav1.CreateOptions{})
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create service, got error: %s", err))
		return
	}

	resp.Diagnostics.Append(serviceToModel(ctx, created, &data)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ServiceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data ServiceResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	namespace := data.Namespace.ValueString()
	if namespace == "" {
		namespace = "default"
	}

	svc, err := r.client.CoreV1().Services(namespace).Get(ctx, data.Name.ValueString(), metav1.GetOptions{})
	if err != nil {
		if errors.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read service, got error: %s", err))
		return
	}

	resp.Diagnostics.Append(serviceToModel(ctx, svc, &data)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ServiceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data ServiceResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	namespace := data.Namespace.ValueString()
	if namespace == "" {
		namespace = "default"
	}

	svc, diags := modelToService(ctx, data, namespace)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	existing, err := r.client.CoreV1().Services(namespace).Get(ctx, data.Name.ValueString(), metav1.GetOptions{})
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read service before update, got error: %s", err))
		return
	}
	svc.ResourceVersion = existing.ResourceVersion
	svc.Spec.ClusterIP = existing.Spec.ClusterIP

	updated, err := r.client.CoreV1().Services(namespace).Update(ctx, svc, metav1.UpdateOptions{})
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update service, got error: %s", err))
		return
	}

	resp.Diagnostics.Append(serviceToModel(ctx, updated, &data)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ServiceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data ServiceResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	namespace := data.Namespace.ValueString()
	if namespace == "" {
		namespace = "default"
	}

	err := r.client.CoreV1().Services(namespace).Delete(ctx, data.Name.ValueString(), metav1.DeleteOptions{})
	if err != nil && !errors.IsNotFound(err) {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete service, got error: %s", err))
		return
	}
}

func (r *ServiceResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	namespace, name, err := parseID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", fmt.Sprintf("Expected format 'namespace/name', got: %s", req.ID))
		return
	}

	svc, apiErr := r.client.CoreV1().Services(namespace).Get(ctx, name, metav1.GetOptions{})
	if apiErr != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to import service, got error: %s", apiErr))
		return
	}

	var data ServiceResourceModel
	resp.Diagnostics.Append(serviceToModel(ctx, svc, &data)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// modelToService converts a ServiceResourceModel to a Kubernetes Service object.
func modelToService(ctx context.Context, data ServiceResourceModel, namespace string) (*corev1.Service, diag.Diagnostics) {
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

	svcType := corev1.ServiceTypeClusterIP
	if !data.Type.IsNull() && !data.Type.IsUnknown() && data.Type.ValueString() != "" {
		svcType = corev1.ServiceType(data.Type.ValueString())
	}

	ports, d := toServicePorts(ctx, data.Ports)
	diags.Append(d...)
	if diags.HasError() {
		return nil, diags
	}

	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:        data.Name.ValueString(),
			Namespace:   namespace,
			Labels:      labels,
			Annotations: annotations,
		},
		Spec: corev1.ServiceSpec{
			Selector: selector,
			Type:     svcType,
			Ports:    ports,
		},
	}

	return svc, diags
}

// serviceToModel converts a Kubernetes Service to a ServiceResourceModel.
func serviceToModel(ctx context.Context, svc *corev1.Service, data *ServiceResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	data.ID = types.StringValue(fmt.Sprintf("%s/%s", svc.Namespace, svc.Name))
	data.Name = types.StringValue(svc.Name)
	data.Namespace = types.StringValue(svc.Namespace)
	data.Type = types.StringValue(string(svc.Spec.Type))
	data.ClusterIP = types.StringValue(svc.Spec.ClusterIP)

	labelsValue, d := fromStringMap(ctx, svc.Labels)
	diags.Append(d...)
	data.Labels = labelsValue

	annotationsValue, d := fromStringMap(ctx, svc.Annotations)
	diags.Append(d...)
	data.Annotations = annotationsValue

	selectorValue, d := fromStringMap(ctx, svc.Spec.Selector)
	diags.Append(d...)
	data.Selector = selectorValue

	portsValue, d := fromServicePorts(ctx, svc.Spec.Ports)
	diags.Append(d...)
	data.Ports = portsValue

	return diags
}

// toServicePorts converts a types.List to a slice of corev1.ServicePort.
func toServicePorts(ctx context.Context, list types.List) ([]corev1.ServicePort, diag.Diagnostics) {
	var diags diag.Diagnostics
	var portModels []ServicePortModel

	diags.Append(list.ElementsAs(ctx, &portModels, false)...)
	if diags.HasError() {
		return nil, diags
	}

	ports := make([]corev1.ServicePort, 0, len(portModels))
	for _, pm := range portModels {
		protocol := corev1.ProtocolTCP
		if !pm.Protocol.IsNull() && pm.Protocol.ValueString() != "" {
			protocol = corev1.Protocol(pm.Protocol.ValueString())
		}

		p := corev1.ServicePort{
			Port:     int32(pm.Port.ValueInt64()),
			Protocol: protocol,
		}

		if !pm.Name.IsNull() {
			p.Name = pm.Name.ValueString()
		}

		if !pm.TargetPort.IsNull() && !pm.TargetPort.IsUnknown() {
			p.TargetPort = intstr.FromInt(int(pm.TargetPort.ValueInt64()))
		} else {
			p.TargetPort = intstr.FromInt(int(pm.Port.ValueInt64()))
		}

		if !pm.NodePort.IsNull() && !pm.NodePort.IsUnknown() && pm.NodePort.ValueInt64() != 0 {
			p.NodePort = int32(pm.NodePort.ValueInt64())
		}

		ports = append(ports, p)
	}

	return ports, diags
}

// fromServicePorts converts a slice of corev1.ServicePort to a types.List.
func fromServicePorts(ctx context.Context, ports []corev1.ServicePort) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics

	portType := types.ObjectType{AttrTypes: servicePortAttrTypes}
	portObjs := make([]attr.Value, 0, len(ports))

	for _, p := range ports {
		portObj, d := types.ObjectValue(servicePortAttrTypes, map[string]attr.Value{
			"name":        types.StringValue(p.Name),
			"port":        types.Int64Value(int64(p.Port)),
			"target_port": types.Int64Value(int64(p.TargetPort.IntVal)),
			"protocol":    types.StringValue(string(p.Protocol)),
			"node_port":   types.Int64Value(int64(p.NodePort)),
		})
		diags.Append(d...)
		portObjs = append(portObjs, portObj)
	}

	list, d := types.ListValue(portType, portObjs)
	diags.Append(d...)

	return list, diags
}
