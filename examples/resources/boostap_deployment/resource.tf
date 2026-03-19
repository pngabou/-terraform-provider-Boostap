resource "boostap_deployment" "example" {
  name      = "my-app"
  namespace = "my-app"

  labels = {
    "app" = "my-app"
  }

  replicas = 2

  selector = {
    "app" = "my-app"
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
