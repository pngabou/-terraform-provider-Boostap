package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// Ensure BoostapProvider satisfies various provider interfaces.
var _ provider.Provider = &BoostapProvider{}
var _ provider.ProviderWithFunctions = &BoostapProvider{}

// BoostapProvider defines the provider implementation.
type BoostapProvider struct {
	// version is set to the provider version on release, "dev" when the
	// provider is built and ran locally, and "test" when running acceptance
	// tests.
	version string
}

// BoostapProviderModel describes the provider data model.
type BoostapProviderModel struct {
	KubeconfigPath types.String `tfsdk:"kubeconfig_path"`
	KubeContext    types.String `tfsdk:"kube_context"`
	Host           types.String `tfsdk:"host"`
	Token          types.String `tfsdk:"token"`
	Insecure       types.Bool   `tfsdk:"insecure"`
}

func (p *BoostapProvider) Metadata(ctx context.Context, req provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "boostap"
	resp.Version = p.version
}

func (p *BoostapProvider) Schema(ctx context.Context, req provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The Boostap provider enables management of Kubernetes resources using Terraform.",
		Attributes: map[string]schema.Attribute{
			"kubeconfig_path": schema.StringAttribute{
				MarkdownDescription: "Path to the kubeconfig file. Defaults to `~/.kube/config`. Can also be set with the `KUBE_CONFIG_PATH` environment variable.",
				Optional:            true,
			},
			"kube_context": schema.StringAttribute{
				MarkdownDescription: "Context to use from the kubeconfig file. Can also be set with the `KUBE_CTX` environment variable.",
				Optional:            true,
			},
			"host": schema.StringAttribute{
				MarkdownDescription: "The Kubernetes API server host URL. Can also be set with the `KUBE_HOST` environment variable.",
				Optional:            true,
			},
			"token": schema.StringAttribute{
				MarkdownDescription: "Bearer token for authenticating to the Kubernetes API server. Can also be set with the `KUBE_TOKEN` environment variable.",
				Optional:            true,
				Sensitive:           true,
			},
			"insecure": schema.BoolAttribute{
				MarkdownDescription: "Whether to skip TLS certificate verification. Can also be set with the `KUBE_INSECURE` environment variable.",
				Optional:            true,
			},
		},
	}
}

func (p *BoostapProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var data BoostapProviderModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	kubeconfigPath := os.Getenv("KUBE_CONFIG_PATH")
	if !data.KubeconfigPath.IsNull() {
		kubeconfigPath = data.KubeconfigPath.ValueString()
	}
	if kubeconfigPath == "" {
		kubeconfigPath = os.ExpandEnv("$HOME/.kube/config")
	}

	kubeContext := os.Getenv("KUBE_CTX")
	if !data.KubeContext.IsNull() {
		kubeContext = data.KubeContext.ValueString()
	}

	host := os.Getenv("KUBE_HOST")
	if !data.Host.IsNull() {
		host = data.Host.ValueString()
	}

	token := os.Getenv("KUBE_TOKEN")
	if !data.Token.IsNull() {
		token = data.Token.ValueString()
	}

	var config *rest.Config
	var err error

	// If host and token are provided directly, use them
	if host != "" && token != "" {
		insecure := false
		if insecureEnv := os.Getenv("KUBE_INSECURE"); insecureEnv == "true" {
			insecure = true
		}
		if !data.Insecure.IsNull() {
			insecure = data.Insecure.ValueBool()
		}

		config = &rest.Config{
			Host:        host,
			BearerToken: token,
			TLSClientConfig: rest.TLSClientConfig{
				Insecure: insecure,
			},
		}
	} else {
		// Try in-cluster config first, then fall back to kubeconfig
		config, err = rest.InClusterConfig()
		if err != nil {
			// Fall back to kubeconfig file
			loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
			loadingRules.ExplicitPath = kubeconfigPath

			configOverrides := &clientcmd.ConfigOverrides{}
			if kubeContext != "" {
				configOverrides.CurrentContext = kubeContext
			}

			kubeConfig := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
				loadingRules,
				configOverrides,
			)

			config, err = kubeConfig.ClientConfig()
			if err != nil {
				resp.Diagnostics.AddError(
					"Unable to create Kubernetes client configuration",
					"An unexpected error occurred when creating the Kubernetes client configuration. "+
						"If the error is not clear, please contact the provider developers.\n\n"+
						"Error: "+err.Error(),
				)
				return
			}
		}
	}

	client, err := kubernetes.NewForConfig(config)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create Kubernetes client",
			"An unexpected error occurred when creating the Kubernetes client. "+
				"If the error is not clear, please contact the provider developers.\n\n"+
				"Error: "+err.Error(),
		)
		return
	}

	resp.DataSourceData = client
	resp.ResourceData = client
}

func (p *BoostapProvider) Resources(ctx context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewNamespaceResource,
		NewDeploymentResource,
		NewServiceResource,
	}
}

func (p *BoostapProvider) DataSources(ctx context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{}
}

func (p *BoostapProvider) Functions(ctx context.Context) []func() function.Function {
	return []func() function.Function{}
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &BoostapProvider{
			version: version,
		}
	}
}
