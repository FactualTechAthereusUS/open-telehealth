#!/usr/bin/env bash
#
# TEMPLATE. Build the image and push it to ECR.
# Replace ACCOUNT_ID and REPO below with your own before using this.
# Usage:  ./scripts/build-and-push.sh <version>
# Example: ./scripts/build-and-push.sh v3
#
set -euo pipefail

# ── config ────────────────────────────────────────────────────────
ACCOUNT_ID="000000000000"
REGION="us-east-1"
REPO="open-telehealth"
PLATFORM="linux/arm64"          # t4g EC2 = arm64  (use linux/amd64 for a t3 EC2)
REGISTRY="${ACCOUNT_ID}.dkr.ecr.${REGION}.amazonaws.com"
IMAGE="${REGISTRY}/${REPO}"
# ──────────────────────────────────────────────────────────────────

# require a version argument
if [ $# -lt 1 ]; then
  echo "Usage: ./scripts/build-and-push.sh <version>   e.g. ./scripts/build-and-push.sh v3"
  exit 1
fi
VERSION="$1"

echo "▶ 1/4  Logging in to ECR..."
aws ecr get-login-password --region "$REGION" \
  | docker login --username AWS --password-stdin "$REGISTRY"

echo "▶ 2/4  Building ${IMAGE}:${VERSION}  (${PLATFORM})..."
docker build --platform "$PLATFORM" \
  -t "${IMAGE}:${VERSION}" \
  -t "${IMAGE}:latest" \
  .

echo "▶ 3/4  Pushing ${VERSION} + latest..."
docker push "${IMAGE}:${VERSION}"
docker push "${IMAGE}:latest"

echo "▶ 4/4  Removing dangling local images..."
docker image prune -f

echo "✅ Done. Pushed ${IMAGE}:${VERSION}  (also tagged :latest)."
