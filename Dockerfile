# syntax=docker/dockerfile:1

# Build on the builder's own platform and cross-compile, so an arm64 laptop
# builds the amd64 image without emulating the Go toolchain.
FROM --platform=$BUILDPLATFORM golang:1.27 AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w" -o /out/hoops ./cmd/hoops

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/hoops /hoops
EXPOSE 8080
ENTRYPOINT ["/hoops"]
