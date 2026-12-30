# FROM golang:stretch as build-env
FROM golang:1.26.12-bookworm@sha256:d82c8c8dab5c865232fec0667bc1d1e7796800739ec1cac0c9ba88dd744adeb0 as build-env

# Install minimum necessary dependencies
ENV PACKAGES curl make git libc-dev bash gcc
RUN apt-get update && apt-get upgrade -y && \
    apt-get install -y $PACKAGES

# Set working directory for the build
WORKDIR /go/src/github.com/UptickNetwork/uptick

# Add source files
COPY . .

# build Ethermint
RUN make build

# Final image
FROM golang:1.26.12-bookworm@sha256:d82c8c8dab5c865232fec0667bc1d1e7796800739ec1cac0c9ba88dd744adeb0 as final

WORKDIR /

RUN apt-get update

# Copy over binaries from the build-env
COPY --from=build-env /go/src/github.com/UptickNetwork/uptick/build/uptickd /
COPY --from=build-env /go/src/github.com/UptickNetwork/uptick/scripts/start-docker.sh /

EXPOSE 26656 26657 1317 8545 8546

# Run uptickd by default, omit entrypoint to ease using container with uptickd
ENTRYPOINT ["/bin/bash", "-c"]
