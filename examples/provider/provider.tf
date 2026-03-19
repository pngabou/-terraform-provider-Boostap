terraform {
  required_providers {
    boostap = {
      source = "pngabou/boostap"
    }
  }
}

provider "boostap" {
  # Use ~/.kube/config by default.
  # kubeconfig_path = "~/.kube/config"
  # kube_context    = "my-context"

  # Or specify the API server and token directly:
  # host  = "https://my-cluster.example.com:6443"
  # token = "my-bearer-token"
}
