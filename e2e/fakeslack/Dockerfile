FROM golang:1.27-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -o /fakeslack .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /fakeslack /fakeslack
ENTRYPOINT ["/fakeslack"]
