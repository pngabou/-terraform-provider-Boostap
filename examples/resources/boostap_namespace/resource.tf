resource "boostap_namespace" "example" {
  name = "my-app"

  labels = {
    "environment" = "production"
    "team"        = "backend"
  }
}
