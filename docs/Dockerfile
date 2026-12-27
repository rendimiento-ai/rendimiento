# The book, built in three stages from the whole repository (build context
# = repository root, so the book can include real source files):
#   1. codemap: generate the code reference from the Go sources
#   2. site:    build the static site with MkDocs Material
#   3. runtime: serve it with an unprivileged nginx on port 8080
# Only the last stage becomes the image; the others are thrown away.
# No "# syntax=" line: BuildKit's own frontend builds it, so a build does
# not first fetch docker/dockerfile:1 from Docker Hub, whose token request
# timed out now and then (docs:build failed, then passed: run 1905, Ruta 70
# and 76). Nothing below needs a newer frontend (no RUN --mount, no heredocs).

FROM golang:1.27-alpine AS codemap
WORKDIR /src
COPY . .
RUN go run ./hack/codemap > /code-map.md

FROM python:3.15-slim AS site
WORKDIR /src
# Dependencies first: this layer is reused until requirements.txt changes.
COPY docs/requirements.txt docs/requirements.txt
# The cluster's PyPI mirror, when it has one (docs: environment/espejos),
# and PyPI itself if the mirror fails. PIP_TRUSTED_HOST comes with a mirror
# over http: without it pip ignores that address.
ARG PIP_INDEX_URL
ARG PIP_TRUSTED_HOST
RUN pip install --no-cache-dir -r docs/requirements.txt || { \
      [ -n "$PIP_INDEX_URL" ] && echo "pip install failed with the mirror; trying pypi.org" && \
      PIP_INDEX_URL=https://pypi.org/simple pip install --no-cache-dir -r docs/requirements.txt; }
COPY . .
COPY --from=codemap /code-map.md docs/content/reference/code-map.md
RUN cd docs && mkdocs build --site-dir /site

FROM nginxinc/nginx-unprivileged:1.31-alpine
COPY --from=site /site /usr/share/nginx/html
COPY docs/nginx.conf /etc/nginx/conf.d/default.conf
EXPOSE 8080
