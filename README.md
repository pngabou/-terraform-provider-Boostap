# Terraform Provider Boostap (Kubernetes)

The **Boostap** Terraform provider lets you manage Kubernetes resources directly from Terraform. It uses the standard kubeconfig file (or in-cluster service-account credentials) to authenticate against a Kubernetes cluster.

## Requirements

- [Terraform](https://developer.hashicorp.com/terraform/downloads) >= 1.5
- [Go](https://golang.org/doc/install) >= 1.22 (to build from source)
- A running Kubernetes cluster and a valid kubeconfig

## Using the Provider

```hcl
terraform {
  required_providers {
    boostap = {
      source  = "pngabou/boostap"
      version = "~> 0.1"
    }
  }
}

provider "boostap" {
  # Defaults to ~/.kube/config
  # kubeconfig_path = "~/.kube/config"
  # kube_context    = "my-context"
}
```

## Resources

| Resource | Description |
|----------|-------------|
| `boostap_namespace` | Manages a Kubernetes Namespace |
| `boostap_deployment` | Manages a Kubernetes Deployment |
| `boostap_service` | Manages a Kubernetes Service |

### `boostap_namespace`

```hcl
resource "boostap_namespace" "example" {
  name = "my-app"

  labels = {
    environment = "production"
  }
}
```

### `boostap_deployment`

```hcl
resource "boostap_deployment" "example" {
  name      = "my-app"
  namespace = "my-app"
  replicas  = 2

  selector = {
    app = "my-app"
  }

  containers = [
    {
      name  = "my-app"
      image = "nginx:1.27"
      ports = [
        {
          container_port = 80
          protocol       = "TCP"
        }
      ]
    }
  ]
}
```

### `boostap_service`

```hcl
resource "boostap_service" "example" {
  name      = "my-app"
  namespace = "my-app"
  type      = "ClusterIP"

  selector = {
    app = "my-app"
  }

  ports = [
    {
      port        = 80
      target_port = 80
    }
  ]
}
```

## Provider Configuration

| Argument | Description | Default |
|----------|-------------|---------|
| `kubeconfig_path` | Path to kubeconfig file. Env: `KUBE_CONFIG_PATH` | `~/.kube/config` |
| `kube_context` | Context name to use. Env: `KUBE_CTX` | Current context |
| `host` | Kubernetes API server URL. Env: `KUBE_HOST` | — |
| `token` | Bearer token for authentication. Env: `KUBE_TOKEN` | — |
| `insecure` | Skip TLS verification. Env: `KUBE_INSECURE` | `false` |

## Building from Source

```sh
git clone https://github.com/pngabou/-terraform-provider-Boostap.git
cd -- -terraform-provider-Boostap
make build
```

## Running Tests

Unit tests:

```sh
make test
```

Acceptance tests (requires a real Kubernetes cluster):

```sh
make testacc
```
