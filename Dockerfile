# syntax=docker/dockerfile:1

# Built by goreleaser (dockers_v2): the build context holds the binaries goreleaser compiled, one directory
# per platform, and the files listed as extra_files. Nothing is compiled here. Use `make container` locally.
FROM alpine:3.25

ARG TARGETPLATFORM
ARG VERSION=unknown
ARG REVISION=unknown

LABEL "steadybit.com.discovery-disabled"="true"
LABEL "version"="${VERSION}"
LABEL "revision"="${REVISION}"
RUN echo "$VERSION" > /version.txt && echo "$REVISION" > /revision.txt

ARG USERNAME=steadybit
ARG USER_UID=10000

# The CI passes the build date as APT_REFRESH, so rebuilding the same commit on a later day refreshes the OS packages.
ARG APT_REFRESH
RUN apk update && apk upgrade --no-cache && rm -rf /var/cache/apk/* && \
    adduser -u $USER_UID -D $USERNAME

USER $USER_UID

WORKDIR /

COPY $TARGETPLATFORM/extension-aws /extension
COPY licenses /licenses

EXPOSE 8085
EXPOSE 8086

ENTRYPOINT ["/extension"]
