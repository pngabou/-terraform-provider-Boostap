resource "boostap_service" "example" {
  name      = "my-app"
  namespace = "my-app"

  labels = {
    "app" = "my-app"
  }

  selector = {
    "app" = "my-app"
  }

  type = "ClusterIP"

  ports = [
    {
      port        = 80
      target_port = 80
      protocol    = "TCP"
    }
  ]
}
