variable "IMAGE_NAMESPACE" {}

variable "GITHUB_SHA" {}

variable "GIT_COMMIT_DATE" {}

group "default" {
  targets = ["viewer-api", "novel-fetcher", "viewer-web"]
}

target "_common" {
  context   = "."
  platforms = ["linux/amd64"]
  pull      = true

  labels = {
    "org.opencontainers.image.source"   = "https://github.com/iuill/narou-viewer"
    "org.opencontainers.image.revision" = GITHUB_SHA
  }
}

target "viewer-api" {
  inherits   = ["_common"]
  dockerfile = "deploy/viewer-api-go/Dockerfile"
  tags       = ["${IMAGE_NAMESPACE}/viewer-api:${GITHUB_SHA}"]
}

target "novel-fetcher" {
  inherits   = ["_common"]
  dockerfile = "deploy/novel-fetcher/Dockerfile"
  tags       = ["${IMAGE_NAMESPACE}/novel-fetcher:${GITHUB_SHA}"]
}

target "viewer-web" {
  inherits   = ["_common"]
  dockerfile = "deploy/viewer-web/Dockerfile"
  tags       = ["${IMAGE_NAMESPACE}/viewer-web:${GITHUB_SHA}"]

  args = {
    VITE_APP_GIT_SHA         = GITHUB_SHA
    VITE_APP_GIT_COMMIT_DATE = GIT_COMMIT_DATE
  }
}
