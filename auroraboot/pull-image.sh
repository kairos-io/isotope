# Sourced by build.sh and build-uki.sh. pull_image REF pulls REF, trying
# again on failure: quay.io's CDN sometimes answers one pull with an error
# page ("pull access denied ... errors.edgesuite.net"), which failed whole
# release jobs that a retry a minute later passed. An image already here is
# not pulled again.
pull_image() {
  local ref="$1" try
  docker image inspect "$ref" >/dev/null 2>&1 && return 0
  for try in 1 2 3 4 5; do
    docker pull -q "$ref" && return 0
    echo "pull of $ref failed (try $try of 5); trying again in $((try * 15)) s" >&2
    sleep $((try * 15))
  done
  echo "could not pull $ref" >&2
  return 1
}
