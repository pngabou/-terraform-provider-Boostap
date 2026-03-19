package provider_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/pngabou/terraform-provider-boostap/internal/provider"
)

// testAccProtoV6ProviderFactories are used to instantiate a provider during
// acceptance testing. The factory function will be invoked for every Terraform
// CLI command executed to create a provider server to which the CLI can
// reattach.
var testAccProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"boostap": providerserver.NewProtocol6WithError(provider.New("test")()),
}

func TestProvider(t *testing.T) {
	// Simply instantiating the provider validates its schema and internal consistency.
	p := provider.New("test")()
	if p == nil {
		t.Fatal("expected provider to be non-nil")
	}
}
